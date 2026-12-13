package reuse

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestFixtureAndReuse(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Dir = r.Name()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
	git("init", "-b", "main")
	for _, dir := range []string{"tree", "invariants/vectors", "fixtures", "testdata"} {
		if err = r.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, text string) {
		t.Helper()
		if err := r.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module fixture\ngo 1.25\n")
	write("tree/demo.go", `package tree
import ("path/filepath";"strings";"unicode";"slices")
// Clean returns a printable extension.
func Clean(s string) string {
 var b strings.Builder
 s,_=strings.CutPrefix(s,".")
 for _,r:=range filepath.Ext(s){if unicode.IsPrint(r){b.WriteRune(r)}}
 if slices.Contains(strings.Split(s,"/"),"skip"){return ""}
 return b.String()
}`)
	write("tree/demo_test.go", `package tree
import ("os";"testing")
func TestData(t *testing.T){for _,p:=range []string{"../fixtures/sample.txt","../testdata/sample.dat","../invariants/vectors/example.json"}{
 b,err:=os.ReadFile(p);if err!=nil||string(b)!="ok"{t.Fatal("missing fixture",p)}
}}`)
	write("fixtures/sample.txt", "ok")
	write("testdata/sample.dat", "ok")
	write("invariants/vectors/example.json", "ok")
	git("add", ".")
	git("commit", "-m", "first")
	s, err := project.Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(r, s)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for key, n := range s.Project.Nodes {
		if n.Name == "Clean" {
			id = key
		}
	}
	if reason := reconstruction.IneligibleReason(r, &s, id); reason != "" {
		t.Fatal(reason)
	}
	q := reconstruction.Request{TreeID: s.Project.ID, Branch: s.Branch, Head: s.Head, Node: id, Revision: s.Project.Nodes[id].Revision}
	other := q
	other.Branch = "another"
	if other.Reusable(&s) {
		t.Fatal("candidate followed another branch")
	}
	detached := s
	detached.Branch = ""
	other.Branch = ""
	other.Head = "different"
	if other.Reusable(&detached) {
		t.Fatal("candidate crossed detached commits")
	}
	q.Candidate, err = project.Source(r, s.Project.Implementations[s.Project.Nodes[id].Implementation], "")
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	first, err := reconstruction.Run(ctx, r, "verify", q, nil)
	if err != nil || first.Verified == "" {
		t.Fatal(err, first)
	}
	git("commit", "--allow-empty", "-m", "unrelated")
	var e Effects
	e.Node = node.Node{Directory: r.Name(), Executables: []string{"ls", "cat"}}
	e.Native = true
	e.Context = ctx
	e.Human = capabilities.All()
	e.Versioned = true
	call := func(args ...string) node.Observation {
		return e.Exec(node.Exec{Argv: append([]string{"conversion"}, args...)})
	}
	records := call("verifications", ".", id)
	if !strings.Contains(records.Stdout, `"current":false`) || !strings.Contains(records.Stdout, `"candidate_reusable":true`) {
		t.Fatal(records)
	}
	raw, _ := json.Marshal(map[string]string{"tree_id": q.TreeID, "node": id, "branch": q.Branch, "head": q.Head, "revision": q.Revision, "candidate": q.Candidate, "verified": first.Verified})
	if call("build", ".", "$1", string(raw)).Exit == 0 {
		t.Fatal("built a stale result")
	}
	reply := call("verify", ".", "$1", string(raw))
	var next reconstruction.Report
	if err = json.Unmarshal([]byte(reply.Stdout), &next); err != nil || next.Head == q.Head || next.Verified == "" {
		t.Fatal(err, reply)
	}
	q.Head = next.Head
	q.Verified = next.Verified
	write("invariants/vectors/example.json", "changed")
	if _, err = reconstruction.Run(ctx, r, "apply", q, nil); err == nil {
		t.Fatal("applied with stale fixture")
	}
	bad, err := reconstruction.Run(ctx, r, "verify", q, nil)
	if err != nil || bad.Verified != "" || len(bad.Checks) != 3 || bad.Checks[1].Passed || !bad.Checks[2].Passed || bad.Samples.Compared != bad.Samples.Total {
		t.Fatal(err, bad)
	}
	write("tree/demo.go", "package tree\n// Clean returns input.\nfunc Clean(s string) string { return s }")
	if _, err = reconstruction.Run(ctx, r, "verify", q, nil); err == nil {
		t.Fatal("reused changed node")
	}
}

func TestBlockers(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	code := `package demo
import "path/filepath"
// Glob uses a file system operation.
func Glob(s string) int { list,_:=filepath.Glob(s);return len(list) }
// A has an unsupported parameter.
func A(a int) bool {return true}
// B has too many parameters.
func B(a,b string) bool {return true}
`
	if err = r.WriteFile("demo.go", []byte(code), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := project.Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(r, s)
	if err != nil {
		t.Fatal(err)
	}
	reasons := map[string]string{}
	for id, n := range s.Project.Nodes {
		reason, detail := reconstruction.Eligibility(r, &s, id)
		reasons[n.Name] = reason
		if n.Name == "Glob" && !strings.Contains(detail, "undefined: filepath.Glob") {
			t.Fatal(reason, detail)
		}
	}
	if reasons["Glob"] != "unsupported standard library: filepath.Glob" || reasons["A"] == "" || reasons["A"] != reasons["B"] {
		t.Fatal(reasons)
	}
}
