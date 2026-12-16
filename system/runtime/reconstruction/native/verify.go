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
	"skyra/system/runtime/steps"
	"slices"
	"strconv"
	"strings"
	"time"

	writes "skyra/system/runtime/executables/studio/writes"
	project "skyra/system/runtime/project"

	"skyra/system/image/studio/act"
)

// Include sibling fixture directories as well as package-local testdata.
func fixture(path string) bool {
	i := strings.LastIndex(path, "/")
	if i < 0 {
		return false
	}
	dir := filepath.Clean(path[:i])
	for _, part := range strings.Split(dir, "/") {
		if part == "testdata" || part == "fixtures" || part == "vectors" {
			return true
		}
	}
	return false
}

// Stage source and build inputs in a private module, with only the selected
// declaration replaced. Recompute this fingerprint for every approval.
func stage(r *os.Root, t target, q Request, dir string) (string, string, error) {
	return stageModule(r, t, q, dir, nil)
}

func stageModule(r *os.Root, t target, q Request, dir string, edits map[string]*fileEdit) (string, string, error) {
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
	enc.Encode([]string{"literal-probes-v1", q.TreeID, q.Node, q.Revision, q.Branch, q.Head, t.path})
	if t.challenge.Hash != "" {
		enc.Encode(t.challenge.Hash)
	}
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
			if path != "go.mod" && path != "go.sum" && !fixture(path) {
				return nil
			}
		}
		data, err := root.ReadFile(path)
		if err != nil {
			return err
		}
		if edit := edits[filepath.Join(base, path)]; edit != nil {
			if !bytes.Equal(data, edit.before) {
				return errors.New("source changed during batch verification")
			}
			edit.rel = path
			data = edit.after
			found = true
		} else if path == rel {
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
	if err = stageCompanion(r, base, dir, enc); err != nil {
		return "", "", err
	}
	return rel, fmt.Sprintf("%x", h.Sum(nil)), nil
}

type verifyKey struct{}

func runGo(ctx context.Context, dir string, args ...string) (string, error) {
	name := args[0]
	if name == "test" {
		name = "test"
		if slices.Contains(args, "-c") {
			name = "compile"
		} else if slices.ContainsFunc(args, func(a string) bool { return strings.HasPrefix(a, "-run=") }) {
			name = "behavior"
		}
	}
	input := []any{ctx.Value(verifyKey{}), strings.ReplaceAll(strings.Join(args, "\x00"), dir, "$STAGE")}
	execute := steps.Do
	if name == "test" || name == "behavior" {
		execute = steps.Independent
	}
	if name == "behavior" {
		data, err := os.ReadFile(filepath.Join(dir, args[len(args)-1], "skyra_reconstruction_test.go"))
		if err != nil {
			return "", err
		}
		input = append(input, digest(data))
	}
	text, err := execute(ctx, name, "exec", "", input, func() (string, error) {
		out, err := invokeGo(ctx, dir, args...)
		return strings.ReplaceAll(out, dir, "$STAGE"), err
	})
	return strings.ReplaceAll(text, "$STAGE", dir), err
}
func invokeGo(ctx context.Context, dir string, args ...string) (string, error) {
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
import skyraSHA "crypto/sha256"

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
 baseEnd:=len(cases)
 cases=append(cases, %#v...)
 challengeStart:=baseEnd+%d
 predictions:=%#v
 var results []map[string]any
 display:=func(v any)string{
 if text,ok:=v.(string);ok{
 if len(text)>80{return fmt.Sprintf("%%+q… (%%d bytes)",text[:80],len(text))}
 return fmt.Sprintf("%%+q",text)
 }
 return fmt.Sprintf("%%#v",v)
 }
 var first any
 varied:=false
 mismatches:=0
 var examples,changes []map[string]any
 capture:=%t
 for i,s:=range cases{
  want,got:=original(s),%s(s)
  if i==0{first=want}else if first!=want{varied=true}
  if want==got && i<challengeStart {continue}
  row:=map[string]any{"index":i,"input":display(s),"original":display(want),"candidate":display(got),"source":"base"}
  if i>=baseEnd {row["source"]="probe"}
  if i>=challengeStart {
   row["source"]="challenge"
   if len(predictions)>0 {
    prediction:=predictions[i-challengeStart]
    if prediction!=nil {row["expected"]=display(prediction)}
    switch {
    case prediction==nil: row["agreement"]="unsure"
    case prediction==want && want==got: row["agreement"]="all_agree"
    case want==got: row["agreement"]="original_candidate"
    case prediction==want: row["agreement"]="original_challenger"
    case prediction==got: row["agreement"]="candidate_challenger"
    default: row["agreement"]="all_differ"
    }
    results=append(results,row)
   }
  }
  if want!=got{
   mismatches++
   if capture{
    row["key"]=fmt.Sprintf("%%x",skyraSHA.Sum256([]byte(fmt.Sprintf("%%#v|%%#v|%%#v",s,want,got))))
    changes=append(changes,row)
   }
   if len(examples)<3 {examples=append(examples,row)}
  }
 }
 if len(results)>0{
  raw,_:=json.Marshal(results)
  t.Logf("SKYRA_CHALLENGES %%s",raw)
 }
 if mismatches>0{
  data,_:=json.Marshal(map[string]any{"mismatches":mismatches,"original_varied":varied,"compared":len(cases),"examples":examples})
  if capture {
   full,_:=json.Marshal(changes)
   t.Logf("SKYRA_CHANGES %%s",full)
   t.Logf("SKYRA_MISMATCH %%s",data)
   return
  }
  t.Fatalf("SKYRA_MISMATCH %%s",data)
 }
 t.Logf("matched %%d inputs, original varied=%%t",len(cases),varied)
}
`

func (p *Report) verify(ctx context.Context, t target, dir, rel, hash string, packages map[string][]Check) {
	ctx = context.WithValue(ctx, verifyKey{}, hash)
	pkg := "./" + filepath.Dir(rel)
	check := func(name string, args ...string) bool {
		out, err := runGo(ctx, dir, args...)
		if name == "Behavior" && len(t.challenge.Cases) > 0 {
			// Extract the full comparison before truncating the compiler log.
			lines := strings.Split(out, "\n")
			for i, line := range lines {
				if _, raw, ok := strings.Cut(line, "SKYRA_CHALLENGES "); ok {
					var results []Counterexample
					if json.Unmarshal([]byte(raw), &results) == nil && len(results) == len(t.challenge.Cases) {
						p.Samples.ChallengeResults = results
						p.Samples.AgreementCounts = map[string]int{}
						for _, row := range results {
							p.Samples.AgreementCounts[row.Agreement]++
						}
						lines[i] = fmt.Sprintf("Compared %d isolated expectations", len(results))
					}
				}
			}
			out = strings.Join(lines, "\n")
			if err == nil && len(p.Samples.ChallengeResults) == 0 {
				err = errors.New("missing challenge comparisons")
			}
		}
		if name == "Behavior" && t.compatibility && err == nil && strings.Contains(out, "--- PASS: TestSkyraReconstruction") {
			lines := strings.Split(out, "\n")
			for i, line := range lines {
				if _, raw, ok := strings.Cut(line, "SKYRA_CHANGES "); ok {
					if json.Unmarshal([]byte(raw), &p.differences) == nil {
						lines[i] = "Captured compatibility differences"
					}
				}
			}
			out = strings.Join(lines, "\n")
			if len(p.differences) > 0 {
				p.complete = true
				err = errors.New("behavior changed")
			}
		}
		if name == "Behavior" && err != nil {
			for _, line := range strings.Split(out, "\n") {
				if _, raw, ok := strings.Cut(line, "SKYRA_MISMATCH "); ok {
					var summary Samples
					if json.Unmarshal([]byte(raw), &summary) == nil && summary.Compared == p.Samples.Total && summary.Varied != nil && summary.Mismatches > 0 && summary.Mismatches <= summary.Compared && len(summary.Examples) == min(3, summary.Mismatches) {
						p.Samples.Compared = summary.Compared
						p.Samples.Varied = summary.Varied
						p.Samples.Mismatches = summary.Mismatches
						p.Samples.Examples = summary.Examples
						p.Counterexample = &summary.Examples[0]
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
	// The package tests see the same staged source for every leaf in a batch.
	if prior := packages[pkg]; prior != nil {
		p.Checks = append(p.Checks, prior...)
	} else {
		if check("Compile", "test", "-c", "-o", filepath.Join(dir, "package.test"), pkg) {
			check("Package tests", "test", "-count=1", "-timeout=45s", pkg)
		}
		if packages != nil {
			packages[pkg] = p.Checks
		}
	}
	if len(p.Checks) != 2 {
		return
	}
	packageOK := p.Checks[1].Passed
	if ctx.Err() != nil {
		return
	}
	// Keep the original private to the comparison test. Act never sees it.
	original := "func" + string(t.data[t.params:t.end])
	extra := probes(original, t.Intent)
	for _, v := range t.priorInputs {
		if !slices.Contains(extra, v) && !slices.Contains(t.challenge.Inputs, v) {
			extra = append(extra, v)
		}
	}
	p.Samples.addProbes(extra)
	if t.challenge.Hash != "" {
		p.Samples.ChallengeSHA = t.challenge.Hash
		for _, v := range t.challenge.Inputs {
			p.Samples.Challenges = append(p.Samples.Challenges, strconv.QuoteToASCII(v))
		}
		p.Samples.Total += len(t.challenge.Inputs)
		p.Samples.Generator += " Isolated challenge inputs run last."
		extra = append(extra, t.challenge.Inputs...)
	}
	var expectations []any
	for _, c := range t.challenge.Cases {
		expectations = append(expectations, c.Expected)
	}
	test := fmt.Sprintf(differential, t.pkg, original, edges, extra, len(p.Samples.Probes), expectations, t.compatibility, t.name)
	for _, pkg := range t.originalImports {
		test = strings.Replace(test, "import \"testing\"", fmt.Sprintf("import \"testing\"\nimport %q", pkg), 1)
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
	defer os.Remove(path)
	ok := check("Behavior", "test", "-v", "-count=1", "-timeout=15s", "-run=^TestSkyraReconstruction$", pkg)
	if n := p.Samples.AgreementCounts["original_candidate"]; n > 0 {
		p.Warning = strings.TrimSpace(p.Warning + fmt.Sprintf(" Both implementations differ from the challenger on %d inputs. Review the intent and the predictions.", n))
	}
	if !ok {
		return
	}
	c := &p.Checks[len(p.Checks)-1]
	marker := fmt.Sprintf("matched %d inputs, original varied=", p.Samples.Total)
	varied := strings.Contains(c.Detail, marker+"true")
	if !strings.Contains(c.Detail, "--- PASS: TestSkyraReconstruction") || (!varied && !strings.Contains(c.Detail, marker+"false")) {
		c.Passed = false
		return
	}
	p.Samples.Compared = p.Samples.Total
	p.Samples.Varied = &varied
	if !varied {
		p.Warning = strings.TrimSpace(p.Warning + " The original returned one value for every input. The result is inconclusive. Build and apply require varied outputs.")
	}
	if packageOK && varied {
		p.Verified = hash
	}
}

func build(ctx context.Context, r *os.Root, dir, rel, hash string, p *Report) error {
	ctx = context.WithValue(ctx, verifyKey{}, hash)
	work, target, prefix := studioBuildTarget(dir)
	list, err := runGo(ctx, work, "list", "-deps", "-f", "{{range .GoFiles}}{{$.Dir}}/{{.}}{{println}}{{end}}", target)
	if err != nil {
		return fmt.Errorf("cannot resolve Skyra runtime: %s %w", list, err)
	}
	if !strings.Contains("\n"+list+"\n", "\n"+filepath.Join(dir, rel)+"\n") {
		return errors.New("this file is not compiled into the Skyra runtime")
	}
	version := prefix + hash[:10]
	output := filepath.Join(dir, "skyra-node")
	dest := filepath.Join("build", "runtimes", version)
	path := filepath.Join(dest, "skyra-node")
	err = steps.Publish(ctx, "build", "exec", path, []string{hash, target, version}, func() error {
		log, err := invokeGo(ctx, work, "build", "-ldflags", "-X main.runtimeVersion="+version, "-o", output, target)
		if err != nil {
			return fmt.Errorf("runtime build failed: %s %w", log, err)
		}
		data, err := os.ReadFile(output)
		if err != nil {
			return err
		}
		if err = r.MkdirAll(dest, 0755); err != nil {
			return err
		}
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
		return nil
	})
	if err != nil {
		return err
	}
	p.Binary = filepath.Join(r.Name(), path)
	p.Version = version
	return nil
}

func Run(ctx context.Context, r *os.Root, op string, q Request, ask Ask) (Report, error) {
	p := Report{Checks: []Check{}}
	if op == "apply" {
		if saved := steps.Applied(ctx); saved != "" {
			if err := json.Unmarshal([]byte(saved), &p); err != nil {
				return p, err
			}
			q.Candidate = p.Candidate
			return p, record(ctx, r, op, q, p)
		}
	}
	s, err := project.Scan(r)
	if err != nil {
		return p, err
	}
	if op == "verify" && q.Reusable(&s) {
		q.Head = s.Head
	}
	t, err := resolveSnapshot(r, &s, q)
	if err != nil {
		return p, err
	}
	p.Head = q.Head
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
	p.CandidateSHA = digest([]byte(p.Candidate))
	if op == "reconstruct" {
		return p, record(ctx, r, op, q, p)
	}
	t.challenge, err = ReadChallenge(r, &s, q.Node)
	if err != nil {
		return p, err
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
		p.verify(ctx, t, dir, rel, hash, nil)
		return p, record(ctx, r, op, q, p)
	}
	if q.Verified == "" {
		return p, errors.New("build and apply require a match with varied original outputs")
	}
	if hash != q.Verified {
		return p, errors.New("candidate or module changed, verify again")
	}
	evidence, err := ReadEvidence(r, q.TreeID)
	if err != nil {
		return p, err
	}
	for _, ev := range evidence[q.Node] {
		if ev.Action == "verify" && ev.Outcome == "matched" && ev.Verified == hash && ev.Candidate == p.CandidateSHA && ev.Samples.Strong() {
			p.Samples = ev.Samples
			break
		}
	}
	if p.Samples == nil {
		return p, errors.New("missing verification with varied original outputs, verify again")
	}
	p.Verified = hash
	switch op {
	case "build":
		err = build(ctx, r, dir, rel, hash, &p)
	case "apply":
		// The human approves this source edit separately from the runtime build.
		shell, e := writes.OpenAt(nil, act.Entry{Directory: r.Name(), Executables: []string{"edit"}})
		if e != nil {
			return p, e
		}
		defer shell.Close()
		before := string(t.data)
		after := string(t.data[:t.start]) + q.Candidate + string(t.data[t.end:])
		saved, e := json.Marshal(p)
		if e != nil {
			return p, e
		}
		_, err = steps.Do(ctx, "apply", "", t.path, steps.Edit{Before: before, After: after, Report: string(saved)}, func() (string, error) {
			result := shell.Exec(act.Exec{Directory: r.Name(), Argv: []string{"edit", t.path, before, after}})
			if result.Exit != 0 {
				return "", errors.New(result.Stderr)
			}
			return string(saved), nil
		})
	default:
		err = errors.New("unknown reconstruction operation")
	}
	if err == nil {
		if e := record(ctx, r, op, q, p); e != nil {
			return p, fmt.Errorf("%s completed but evidence could not be saved: %w", op, e)
		}
	}
	return p, err
}
