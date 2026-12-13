package decisions

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestInvestigationAndCommit(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err = r.Mkdir("other", 0700); err != nil {
		t.Fatal(err)
	}
	for path, src := range map[string]string{
		"go.mod": "module demo\ngo 1.25\n",
		"core.go": `package demo
import "strings"
// Clean removes surrounding space.
func Clean(s string)string{return strings.TrimSpace(s)}
func helper(s string)string{return Clean(s)}
func shadow(Clean func(string)string){ Clean("x") }
`,
		"core_test.go": `package demo
func TestClean(){helper("hi")}`,
		"other/use.go": `package other
import d "demo"
func use(){d.Clean("hello")}
func Clean(){}
func unrelated(){Clean()}`,
	} {
		if err = r.WriteFile(path, []byte(src), 0600); err != nil {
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
	for key, n := range s.Project.Nodes {
		if n.Name == "Clean" && s.Project.Implementations[n.Implementation].Path == "core.go" {
			id = key
		}
	}
	var e Effects
	e.Node = node.Node{Directory: r.Name(), Executables: []string{"ls", "cat"}}
	e.Versioned = true
	e.Human = capabilities.All()
	call := func(op string) node.Observation { return e.Exec(node.Exec{Argv: []string{"conversion", op, ".", id}}) }
	if help := e.Exec(node.Exec{Argv: []string{"help", "conversion"}}); !strings.Contains(help.Stdout, "d.decision(") {
		t.Fatal(help)
	}
	for op, count := range map[string]int{"callers": 2, "dependencies": 1, "tests": 1, "history": 0} {
		o := call(op)
		var v struct {
			Count    int
			Findings []finding
		}
		if o.Exit != 0 || json.Unmarshal([]byte(o.Stdout), &v) != nil || v.Count != count {
			t.Fatal(op, o)
		}
		if op == "tests" && len(v.Findings[0].Via) != 2 || op == "dependencies" && v.Findings[0].Import != "strings" {
			t.Fatal(o)
		}
	}
	if e.Exec(node.Exec{Argv: []string{"conversion", "tests", "other", id}}).Exit == 0 {
		t.Fatal("escaped focus")
	}
	evidence := call("callers").Stdout
	rec := project.DecisionRecord{Node: id, Question: "private decision", Alternatives: []string{"keep", "remove"}, Recommendation: "remove", Reasoning: "private rationale", Confidence: "medium", Evidence: []project.Citation{{Ref: "$7", Tool: "conversion.callers", Snapshot: evidence}}}
	d := project.Draft{TreeID: s.Project.ID, TreeRevision: s.Project.Revision, Message: "Clarify", Changes: []project.Change{{Node: id, Revision: s.Project.Nodes[id].Revision, Goal: "Clean trims leading and trailing Unicode whitespace."}}, Records: []project.DecisionRecord{rec}}
	proposal, err := project.NewProposal(&s, d)
	if err != nil {
		t.Fatal(err)
	}
	d.Records[0].Node = "elsewhere"
	if proposal.Valid() || d.ValidateRecords() == nil {
		t.Fatal("mutated decision passed review")
	}
	d.Records[0].Node = id
	if result, err := project.Decide(r, proposal, "accept"); err != nil || result.Status != "accepted" {
		t.Fatal(result, err)
	}
	s, err = project.Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	saved := s.Project.Commits[proposal.ID].Proposal
	if !saved.Valid() || len(saved.Records) != 1 || saved.Records[0].Evidence[0].Snapshot != evidence {
		t.Fatal("lost evidence")
	}
	var fresh Effects
	fresh.Node = e.Node
	fresh.Versioned = true
	fresh.Human = e.Human
	o := fresh.Exec(node.Exec{Argv: []string{"conversion", "history", ".", id}})
	if !strings.Contains(o.Stdout, "private rationale") || strings.Contains(o.Stdout, "snapshot") {
		t.Fatal(o)
	}
	ctx := context.Background()
	ask := func(answer string) reconstruction.Ask {
		return func(system, input string) (string, error) {
			for _, secret := range []string{"private decision", "private rationale", "helper(", "other/use.go", "conversion.callers"} {
				if strings.Contains(system+input, secret) {
					t.Fatal("leak", secret)
				}
			}
			return answer, nil
		}
	}
	if _, err = reconstruction.GenerateChallenge(ctx, r, &s, id, ask(`[{"input":" x ","expected":"x"}]`)); err != nil {
		t.Fatal(err)
	}
	q := reconstruction.Request{TreeID: s.Project.ID, Node: id, Revision: s.Project.Nodes[id].Revision}
	if _, err = reconstruction.Run(ctx, r, "reconstruct", q, ask(`func Clean(s string)string{return strings.TrimSpace(s)}`)); err != nil {
		t.Fatal(err)
	}
	if err = r.WriteFile("core.go", []byte("package demo"), 0600); err != nil {
		t.Fatal(err)
	}
	if call("callers").Exit == 0 {
		t.Fatal("accepted stale file")
	}
	e.Node.Executables = []string{"ls"}
	if call("history").Exit == 0 {
		t.Fatal("missing grant")
	}
}
