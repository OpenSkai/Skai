package reconstruction

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	project "skyra/typesys-prototype/experiment/86-living-tree"
)

const alternative = `func lineCount(s string) int {
 lines:=0
 for i:=0;i<len(s);i++{
  if i==0 || s[i-1]=='\n' {lines++}
 }
 return lines
}`

func TestReconstruction(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	write := func(path, data string) {
		t.Helper()
		if err := root.WriteFile(path, []byte(data), 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err = root.Mkdir("act", 0755); err != nil {
		t.Fatal(err)
	}
	write("go.mod", "module demo\ngo 1.25\n")
	data, err := os.ReadFile("../../act/pages.go")
	if err != nil {
		t.Fatal(err)
	}
	src := "package act\nimport \"strings\"\n" + string(data[strings.Index(string(data), "// lineCount"):strings.Index(string(data), "// pageItems")]) + "var secret=42\nvar _ = strings.TrimSpace\n"
	write("act/pages.go", src)
	write("act/pages_test.go", `package act
import "testing"
func TestEmpty(t *testing.T){if lineCount("")!=0{t.Fatal("empty")}}`)
	s, err := project.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(root, s)
	if err != nil {
		t.Fatal(err)
	}
	var q Request
	for id, n := range s.Project.Nodes {
		if n.Name == "lineCount" {
			q = Request{TreeID: s.Project.ID, Node: id, Revision: n.Revision}
		}
	}
	ask := func(system, input string) (string, error) {
		if strings.Contains(system+input, "secret") || strings.Contains(system+input, "strings.Count(s,") || strings.Contains(system+input, root.Name()) || !strings.Contains(input, "final LF") || !strings.Contains(input, "func lineCount(s string) int") {
			t.Fatal(system, input)
		}
		return alternative, nil
	}
	ctx := context.Background()
	run := func(op string) Report {
		t.Helper()
		p, err := Run(ctx, root, op, q, ask)
		if err != nil {
			t.Fatal(op, err)
		}
		return p
	}
	candidate := run("reconstruct").Candidate
	q.Candidate = "func lineCount(s string) int { return 0 }"
	bad := run("verify")
	if len(bad.Checks) != 3 || bad.Checks[2].Passed || bad.Verified != "" || !strings.Contains(bad.Checks[2].Detail, "original") {
		t.Fatal(bad)
	}
	if bad.Counterexample == nil || bad.Counterexample.Input != `"\n"` || bad.Counterexample.Original != "1" || bad.Counterexample.Candidate != "0" || bad.Samples.Compared != bad.Samples.Total || bad.Samples.Mismatches < 4 || len(bad.Samples.Examples) != 3 || bad.Samples.Varied == nil || !*bad.Samples.Varied || bad.Warning == "" || bad.Reviewed {
		t.Fatal(bad)
	}
	t.Logf("counterexample input %s, original %s, candidate %s", bad.Counterexample.Input, bad.Counterexample.Original, bad.Counterexample.Candidate)
	evidence, err := ReadEvidence(root, q.TreeID)
	if err != nil || len(evidence[q.Node]) != 2 || evidence[q.Node][0].Outcome != "divergent" {
		t.Fatal(err, evidence)
	}
	record := evidence[q.Node][0]
	if record.Review == nil || record.Review.Source != "comment" || record.Counterexample == nil || *record.Counterexample != *bad.Counterexample || record.Samples.Compared != bad.Samples.Total || record.Samples.Mismatches != bad.Samples.Mismatches {
		t.Fatal(record)
	}
	q.Candidate = candidate
	p := run("verify")
	if p.Samples.Total != 5470+len(p.Samples.Probes) || !p.Samples.Strong() || strings.Join(p.Samples.EdgeCases[:3], ",") != `"","\n","\n\n"` {
		t.Fatal(p.Samples)
	}
	if len(p.Checks) != 3 || p.Verified == "" {
		t.Fatal(p)
	}
	q.Verified = p.Verified
	current, _ := root.ReadFile("act/pages.go")
	if string(current) != src {
		t.Fatal("verification edited source")
	}
	write("act/new.go", "package act\n")
	if _, err = Run(ctx, root, "apply", q, nil); err == nil {
		t.Fatal("accepted changed module")
	}
	if err = root.Remove("act/new.go"); err != nil {
		t.Fatal(err)
	}
	run("apply")
	changed, _ := root.ReadFile(filepath.Join("act", "pages.go"))
	if !strings.Contains(string(changed), candidate) || !strings.Contains(string(changed), "var secret=42") {
		t.Fatal(string(changed))
	}
	if _, err = Run(ctx, root, "apply", q, nil); err == nil {
		t.Fatal("stale revision")
	}
}

func TestRejectExtraAuthority(t *testing.T) {
	leaf := target{contract: contract{Signature: "func f(s string) int"}}
	for _, code := range []string{"func f(s string) int { return secret }", "func f(s string) int {return 1}; func init(){}", "func f(s int) int{return s}", "func f(s string) int{panic(s)}", "func f(s string) int {os.Exit(1);return 0}"} {
		if _, err := leaf.validate(code); err == nil {
			t.Fatal(code)
		}
	}
}
