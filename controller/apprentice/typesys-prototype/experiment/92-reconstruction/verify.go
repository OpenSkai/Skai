package reconstruction

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	writes "skyra/typesys-prototype/experiment/85-first-writes"
	"skyra/typesys-prototype/experiment/node"
)

// Stage source and build inputs in a private module, with only the selected
// declaration replaced. Recompute this fingerprint for every approval.
func stage(r *os.Root, t target, q Request, dir string) (string, string, error) {
	base := filepath.Dir(t.path)
	for {
		if _, err := r.Stat(filepath.Join(base, "go.mod")); err == nil {
			break
		}
		if base == "." {
			return "", "", errors.New("no Go module for this function")
		}
		base = filepath.Dir(base)
	}
	root, err := r.OpenRoot(base)
	if err != nil {
		return "", "", err
	}
	defer root.Close()
	rel, err := filepath.Rel(base, t.path)
	if err != nil {
		return "", "", err
	}
	h := sha256.New()
	enc := json.NewEncoder(h)
	enc.Encode([]string{q.TreeID, q.Node, q.Revision, q.Branch, q.Head, t.path})
	found := false
	err = fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", ".skyra", ".lake", "build", ".build", "node_modules":
				return fs.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		switch filepath.Ext(path) {
		case ".go", ".star", ".yaml", ".md":
		default:
			if path != "go.mod" && path != "go.sum" && !strings.Contains(path, "/testdata/") {
				return nil
			}
		}
		data, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		if path == rel {
			if !bytes.Equal(data, t.data) {
				return errors.New("source changed during reconstruction")
			}
			found = true
			data = []byte(string(data[:t.start]) + q.Candidate + string(data[t.end:]))
		}
		enc.Encode([]string{path, digest(data)})
		dest := filepath.Join(dir, path)
		if err = os.MkdirAll(filepath.Dir(dest), 0700); err != nil {
			return err
		}
		return os.WriteFile(dest, data, 0600)
	})
	if err != nil {
		return "", "", err
	}
	if !found {
		return "", "", errors.New("target is outside the staged module")
	}
	return rel, fmt.Sprintf("%x", h.Sum(nil)), nil
}

func runGo(ctx context.Context, dir string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOPROXY=off", "GOTOOLCHAIN=auto", "GOFLAGS=-mod=readonly")
	cmd.WaitDelay = time.Second
	data, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return strings.TrimSpace(string(data)), err
}

const differential = `package %s
import "testing"
import "encoding/json"
import "fmt"

func TestSkyraReconstruction(t *testing.T) {
 original := %s
 cases:=%#v
 // Enumerate every short string over four classes of byte.
 for size:=2;size<=6;size++{
  for n:=0;n<1<<(2*size);n++{
   buf:=make([]byte,size)
   for i:=range buf {buf[i]="a\n\r\x00"[(n>>(2*i))&3]}
   cases=append(cases,string(buf))
  }
 }
 cases=append(cases,string(make([]byte,65536)))
 display:=func(v any)string{
 if text,ok:=v.(string);ok&&len(text)>80{return fmt.Sprintf("%%q… (%%d bytes)",text[:80],len(text))}
 return fmt.Sprintf("%%#v",v)
 }
 for i,s:=range cases{
  want,got:=original(s),%s(s)
  if want!=got{
   data,_:=json.Marshal(map[string]any{"index":i,"input":display(s),"original":display(want),"candidate":display(got)})
   t.Fatalf("SKYRA_MISMATCH %%s",data)
  }
 }
 t.Logf("matched %%d inputs",len(cases))
}
`

func (p *Report) verify(ctx context.Context, t target, dir, rel, hash string) {
	pkg := "./" + filepath.Dir(rel)
	check := func(name string, args ...string) bool {
		out, err := runGo(ctx, dir, args...)
		if name == "Behavior" && err != nil {
			for _, line := range strings.Split(out, "\n") {
				if _, raw, ok := strings.Cut(line, "SKYRA_MISMATCH "); ok {
					var c Counterexample
					if json.Unmarshal([]byte(raw), &c) == nil && c.Input != "" && c.Original != c.Candidate && c.Index >= 0 && c.Index < p.Samples.Total {
						p.Counterexample = &c
						p.Samples.Compared = c.Index + 1
						break
					}
				}
			}
		}
		if err != nil {
			out = err.Error() + "\n" + out
		}
		if len(out) > 4000 {
			out = out[:4000] + "…"
		}
		p.Checks = append(p.Checks, Check{name, err == nil, out})
		return err == nil
	}
	files, err := runGo(ctx, dir, "list", "-f", "{{range .GoFiles}}{{.}}{{println}}{{end}}", pkg)
	if err != nil || !strings.Contains("\n"+files+"\n", "\n"+filepath.Base(rel)+"\n") {
		p.Checks = append(p.Checks, Check{"Compile", false, "Selected file unavailable for this build. " + files})
		return
	}
	if !check("Compile", "test", "-c", "-o", filepath.Join(dir, "package.test"), pkg) {
		return
	}
	if !check("Package tests", "test", "-count=1", "-timeout=45s", pkg) {
		return
	}
	// Keep the original private to the comparison test. Act never sees it.
	original := "func" + string(t.data[t.params:t.end])
	test := fmt.Sprintf(differential, t.pkg, original, edges, t.name)
	if t.usesStrings {
		test = strings.Replace(test, "import \"testing\"", "import \"testing\"\nimport \"strings\"", 1)
	}
	path := filepath.Join(dir, filepath.Dir(rel), "skyra_reconstruction_test.go")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		p.Checks = append(p.Checks, Check{"Behavior", false, "comparison test name already exists"})
		return
	}
	if err := os.WriteFile(path, []byte(test), 0600); err != nil {
		p.Checks = append(p.Checks, Check{"Behavior", false, err.Error()})
		return
	}
	if !check("Behavior", "test", "-v", "-count=1", "-timeout=15s", "-run=^TestSkyraReconstruction$", pkg) {
		return
	}
	c := &p.Checks[len(p.Checks)-1]
	if !strings.Contains(c.Detail, "--- PASS: TestSkyraReconstruction") || !strings.Contains(c.Detail, fmt.Sprintf("matched %d inputs", p.Samples.Total)) {
		c.Passed = false
		return
	}
	p.Samples.Compared = p.Samples.Total
	p.Verified = hash
}

func build(ctx context.Context, r *os.Root, dir, rel, hash string, p *Report) error {
	list, err := runGo(ctx, dir, "list", "-deps", "-f", "{{range .GoFiles}}{{$.Dir}}/{{.}}{{println}}{{end}}", "./experiment/studio")
	if err != nil {
		return fmt.Errorf("cannot resolve Skyra runtime: %s %w", list, err)
	}
	if !strings.Contains("\n"+list+"\n", "\n"+filepath.Join(dir, rel)+"\n") {
		return errors.New("this file is not compiled into the Skyra runtime")
	}
	version := "92-" + hash[:10]
	output := filepath.Join(dir, "skyra-node")
	log, err := runGo(ctx, dir, "build", "-ldflags", "-X main.runtimeVersion="+version, "-o", output, "./experiment/studio")
	if err != nil {
		return fmt.Errorf("runtime build failed: %s %w", log, err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		return err
	}
	dest := filepath.Join("build", "runtimes", version)
	if err = r.MkdirAll(dest, 0755); err != nil {
		return err
	}
	path := filepath.Join(dest, "skyra-node")
	tmp := filepath.Join(dest, ".node-"+digest(data)[:16])
	file, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0755)
	if err != nil {
		return err
	}
	defer r.Remove(tmp)
	_, err = file.Write(data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = r.Rename(tmp, path); err != nil {
		return err
	}
	p.Binary = filepath.Join(r.Name(), path)
	p.Version = version
	return nil
}

func Run(ctx context.Context, r *os.Root, op string, q Request, ask Ask) (Report, error) {
	p := Report{Checks: []Check{}}
	t, err := resolve(r, q)
	if err != nil {
		return p, err
	}
	p.Review = t.review
	if op == "reconstruct" {
		q.Candidate, err = generate(ctx, t.contract, ask)
		if err != nil {
			return p, err
		}
	}
	q.Candidate, err = t.validate(q.Candidate)
	if err != nil {
		return p, err
	}
	p.Candidate = q.Candidate
	if op == "reconstruct" {
		return p, record(r, op, q, p)
	}
	dir, err := os.MkdirTemp("", "skyra-verify-")
	if err != nil {
		return p, err
	}
	defer os.RemoveAll(dir)
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return p, err
	}
	rel, hash, err := stage(r, t, q, dir)
	if err != nil {
		return p, err
	}
	if op == "verify" {
		p.Samples = SamplePlan()
		p.verify(ctx, t, dir, rel, hash)
		return p, record(r, op, q, p)
	}
	if hash != q.Verified {
		return p, errors.New("candidate or module changed, verify again")
	}
	p.Verified = hash
	switch op {
	case "build":
		err = build(ctx, r, dir, rel, hash, &p)
	case "apply":
		// The human approves this source edit separately from the runtime build.
		shell, e := writes.OpenAt(nil, node.Node{Directory: r.Name(), Executables: []string{"edit"}})
		if e != nil {
			return p, e
		}
		defer shell.Close()
		before := string(t.data)
		after := string(t.data[:t.start]) + q.Candidate + string(t.data[t.end:])
		result := shell.Exec(node.Exec{Directory: r.Name(), Argv: []string{"edit", t.path, before, after}})
		if result.Exit != 0 {
			return p, errors.New(result.Stderr)
		}
	default:
		err = errors.New("unknown reconstruction operation")
	}
	if err == nil {
		if e := record(r, op, q, p); e != nil {
			return p, fmt.Errorf("%s completed but evidence could not be saved: %w", op, e)
		}
	}
	return p, err
}
