package challenges

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"

	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestIsolatedChallenge(t *testing.T) {
	ctx := context.Background()
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for path, text := range map[string]string{
		"go.mod": "module demo\ngo 1.25\n",
		"hidden_file.go": `package demo
import ("path/filepath";"strings")
var _ = filepath.Dir
// fixture checks for the fixtures directory.
func fixture(path string) bool {
 for _,part:=range strings.Split(filepath.ToSlash(filepath.Dir(path)), "/") {
   if part=="fixtures" {return true}
 }
 return false
}
`,
	} {
		if err := r.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := project.Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(r, s)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for k, n := range s.Project.Nodes {
		if n.Name == "fixture" {
			id = k
		}
	}
	q := reconstruction.Request{TreeID: s.Project.ID, Node: id, Revision: s.Project.Nodes[id].Revision, Candidate: `func fixture(path string) bool {
 candidateParts:=strings.Split(path,"/")
 for _,part:=range candidateParts[:len(candidateParts)-1]{if part=="fixtures"{return true}}
 return false
}`}
	old, err := reconstruction.Run(ctx, r, "verify", q, nil)
	if err != nil || old.Verified == "" {
		t.Fatal(err, old)
	}
	q.Verified = old.Verified
	d := project.Draft{TreeID: q.TreeID, TreeRevision: s.Project.Revision, Message: "Try fixture", Changes: []project.Change{{Node: id, Revision: q.Revision, Goal: old.Candidate, Source: &project.ImplementationReview{Ref: "$5"}}}}
	batch, err := reconstruction.VerifyBatch(ctx, r, &s, d)
	if err != nil || batch.Changes[0].Source.Status != "matched" {
		t.Fatal(batch, err)
	}
	var e Effects
	e.Context = ctx
	e.Human = capabilities.All()
	e.Node = node.Node{Goal: "private discussion", Directory: r.Name(), Executables: []string{"ls", "cat"}}
	e.Versioned = true
	calls := 0
	e.GenerateInputs = func(system, input string) (string, error) {
		calls++
		var payload map[string]string
		if json.Unmarshal([]byte(input), &payload) != nil || len(payload) != 2 || payload["Signature"] != "func fixture(path string) bool" || payload["Intent"] != s.Project.Intents[s.Project.Nodes[id].Intent] {
			t.Fatal("unexpected contract", input)
		}
		for _, private := range []string{"hidden_file", "private discussion", "candidateParts", "filepath.Dir", "Dependencies", r.Name()} {
			if strings.Contains(system+input, private) {
				t.Fatal("leaked", private)
			}
		}
		return `[{"input":"fixtures/../main.go","expected":true},{"input":"quote\"\n\\","unsure":true}]`, nil
	}
	call := func(op string) node.Observation { return e.Exec(node.Exec{Argv: []string{"conversion", op, ".", id}}) }
	for i := 0; i < 2; i++ {
		result := call("challenge")
		var suite reconstruction.Challenge
		if result.Exit != 0 || json.Unmarshal([]byte(result.Stdout), &suite) != nil || len(suite.Inputs) != 2 || suite.Hash == "" || calls != 1 {
			t.Fatal(result, calls)
		}
	}
	if records := call("verifications"); !strings.Contains(records.Stdout, "isolated challenge inputs changed") {
		t.Fatal(records)
	}
	if _, err = reconstruction.Run(ctx, r, "apply", q, nil); err == nil {
		t.Fatal("applied a pre-challenge verification")
	}
	if _, err = project.DecideWithSource(r, batch, "accept", reconstruction.ApplyBatch); !errors.Is(err, project.ErrReverify) {
		t.Fatal(err)
	}
	candidate, err := reconstruction.Run(ctx, r, "reconstruct", q, func(system, input string) (string, error) {
		if strings.Contains(system+input, "fixtures/../main.go") {
			t.Fatal("writer saw test data")
		}
		return q.Candidate, nil
	})
	if err != nil || candidate.Candidate != old.Candidate {
		t.Fatal(err, candidate)
	}
	check, err := reconstruction.Run(ctx, r, "verify", q, nil)
	if err != nil || check.VerificationOutcome() != "divergent" || check.Samples.Total != old.Samples.Total+2 || check.Samples.Mismatches != 1 || check.Samples.AgreementCounts["unsure"] != 1 || check.Counterexample.Source != "challenge" || check.Counterexample.Agreement != "candidate_challenger" || check.Counterexample.Expected != "true" || check.Counterexample.Input != `"fixtures/../main.go"` {
		t.Fatal(err, check)
	}
	fresh, err := reconstruction.Reverify(ctx, r, batch)
	if err != nil || fresh.Changes[0].Source.Status != "divergent" || !strings.Contains(fresh.Changes[0].Source.Details, "fixtures/../main.go") {
		t.Fatal(err, fresh)
	}
	if err = s.Project.SetIntent(id, "New contract"); err != nil {
		t.Fatal(err)
	}
	if prior, err := reconstruction.ReadChallenge(r, &s, id); err != nil || prior.Hash != "" {
		t.Fatal("suite carried to revised intent")
	}
	for _, bad := range []string{`[null]`, `{"inputs":["a"]}`, `[]`, `func fake() {}`} {
		if _, err = reconstruction.GenerateChallenge(ctx, r, &s, id, func(string, string) (string, error) { return bad, nil }); err == nil {
			t.Fatal("accepted non-inputs", bad)
		}
	}
}
