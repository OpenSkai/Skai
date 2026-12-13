package gate

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
)

func TestEvidenceGate(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	write := func(path, src string) {
		t.Helper()
		if err := root.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module sample\ngo 1.25\n")
	write("frozen.go", "//go:build frozen\n\npackage sample\n// Frozen returns the length.\nfunc Frozen(s string) int{return len(s)}")
	write("sample.go", `package sample
// Constant ignores its input.
func Constant(s string) bool {return false}
// Marker handles "intent-only" too.
func Marker(s string) bool {return s=="code-only"}
// Text returns a valid Unicode string.
func Text(s string) string {return string([]rune(s))}
`)
	s, err := project.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(root, s)
	if err != nil {
		t.Fatal(err)
	}
	requests := map[string]reconstruction.Request{}
	for id, n := range s.Project.Nodes {
		if n.Kind == "function" {
			requests[n.Name] = reconstruction.Request{TreeID: s.Project.ID, Node: id, Revision: n.Revision}
		}
	}
	if reason := reconstruction.IneligibleReason(root, &s, requests["Frozen"].Node); !strings.Contains(reason, "build constraints") {
		t.Fatal(reason)
	}
	run := func(name, candidate string) reconstruction.Report {
		t.Helper()
		q := requests[name]
		q.Candidate = candidate
		result, err := reconstruction.Run(context.Background(), root, "verify", q, nil)
		if err != nil {
			t.Fatal(err)
		}
		if !result.Samples.Strong() {
			for _, op := range []string{"build", "apply"} {
				q.Verified = result.Verified
				if _, err := reconstruction.Run(context.Background(), root, op, q, nil); err == nil || !strings.Contains(err.Error(), "varied") {
					t.Fatal(op, err)
				}
			}
		}
		return result
	}
	weak := run("Constant", "func Constant(s string) bool {return false}")
	if weak.VerificationOutcome() != "inconclusive" || weak.Verified != "" || weak.Samples.Varied == nil || *weak.Samples.Varied || !strings.Contains(weak.Warning, "inconclusive") {
		t.Fatal(weak)
	}
	wrong := run("Marker", "func Marker(s string) bool {return false}")
	if wrong.Counterexample == nil || wrong.Counterexample.Source != "probe" || wrong.Counterexample.Input != `"code-only"` || !slices.Contains(wrong.Samples.Probes, `"intent-only"`) {
		t.Fatal(wrong)
	}
	diff := run("Text", "func Text(s string) string {return s}")
	if diff.Counterexample == nil || diff.Counterexample.Original != `"\ufffd"` || diff.Counterexample.Candidate != `"\xff"` {
		t.Fatal(diff.Counterexample)
	}
}
