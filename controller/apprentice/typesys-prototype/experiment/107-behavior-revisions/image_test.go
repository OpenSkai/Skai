package revisions

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	commits "skyra/typesys-prototype/experiment/94-tree-commits"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestBehaviorRevision(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for path, src := range map[string]string{"go.mod": "module demo\ngo 1.25\n", "a.go": "package demo\n// A counts bytes.\nfunc A(s string) int{return len(s)}\n// B counts bytes.\nfunc B(s string) int{return len(s)}\n"} {
		if err := r.WriteFile(path, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := project.Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = project.Save(r, s); err != nil {
		t.Fatal(err)
	}
	var e Effects
	e.Context = context.Background()
	e.Node = node.Node{Goal: "review", Directory: r.Name(), Executables: []string{"ls", "cat"}}
	e.Human = capabilities.All()
	e.Versioned = true
	core, err := Boot(e.Node, e.Human)
	if err != nil {
		t.Fatal(err)
	}
	e.GenerateInputs = func(_, input string) (string, error) {
		if strings.Contains(input, "len(s)") || strings.Contains(input, "private discussion") {
			t.Fatal(input)
		}
		return `[{"input":"W","expected":2},{"input":"X","expected":2},{"input":"Y","expected":2},{"input":"Z","expected":2}]`, nil
	}
	e.Generate = func(_, input string) (string, error) {
		if strings.Contains(input, "len(s)") || strings.Contains(input, "private discussion") {
			t.Fatal(input)
		}
		if strings.Contains(input, "func B(") {
			return "func B(s string) int{return len([]byte(s))}", nil
		}
		if !strings.Contains(input, "extra") {
			t.Fatal(input)
		}
		return `func A(s string) int{if s=="W"||s=="X"||s=="Y"||s=="Z"{return 2};return len(s)}`, nil
	}
	var cards []*project.Proposal
	run := func(code, want string) {
		t.Helper()
		calls := 0
		_, err := core.Run("continue", images.Driver{Exec: func(req node.Exec) node.Observation {
			o := e.Exec(req)
			if p := commits.Published(req, o); p != nil {
				cards = append(cards, p)
			}
			return o
		}, Ask: func(_, delta string) (string, error) {
			calls++
			if calls == 1 {
				data, _ := json.Marshal(map[string]string{"program": code})
				return string(data), nil
			}
			if !strings.Contains(delta, want) {
				t.Fatal(delta)
			}
			return `{"message":"ok"}`, nil
		}})
		if err != nil || calls != 2 {
			t.Fatal(err, calls)
		}
	}
	run(`rows=tools.tree().nodes
a=[x for x in rows if x.name.text=="A"][0]
b=[x for x in rows if x.name.text=="B"][0]
d=tools.conversion.draft()
d.set_intent(a,"Count bytes with an extra unit for uppercase W through Z alone")
suite=d.challenge(a)
candidate=d.reconstruct(a)
d.verify(a)`, "enable Native Go")
	e.Native = true
	run(`check=d.verify(a)
diff=d.compatibility(a)`, `"mismatches":4`)
	run(`why=d.decision("Why?",["keep","add"],"add","private discussion",[check],"high",node=a)
other=tools.conversion.draft()
other.allow_change(diff.changed[0],why)`, "from this draft")
	run(`for case in diff.changed:
    d.allow_change(case,why)
d.set_intent(b,"Count every byte")
d.challenge(b)
d.reconstruct(b)
d.verify(b)
receipt=d.propose("change and preserve")`, "pending")
	if len(cards) != 1 {
		t.Fatal(cards)
	}
	p := *cards[0]
	c := p.Changes[0]
	if c.Source.Status != "intentional" || c.Source.Differences != 4 || len(c.Source.Plan.Allowed) != 4 || p.Changes[1].Source.Status != "matched" {
		t.Fatal(c.Source)
	}
	// An already accepted intent can reuse a held candidate. The old,
	// blocked proposal never has to be edited in place.
	run(`existing=tools.conversion.draft()
current=tools.conversion.reconstruct(b)
existing.include(current)
existing.challenge(b)
current_check=existing.verify(b)
existing.propose("Reuse a current reconstruction")`, "pending")
	if len(cards) != 2 || cards[1].Changes[0].Source.Status != "matched" || cards[1].Changes[0].Source.Plan.Previous != cards[1].Changes[0].Source.Plan.Intent {
		t.Fatal("current contract reuse failed")
	}
	live, err := project.Scan(r)
	if err != nil || live.Project.Nodes[c.Node].Revision != c.Revision {
		t.Fatal(err, "preview changed current state")
	}
	for _, change := range p.Changes {
		if suite, err := reconstruction.ReadChallenge(r, &live, change.Node); err != nil || suite.Hash != "" {
			t.Fatal("speculation changed live suite", err)
		}
	}
	var edited project.Draft
	raw, _ := json.Marshal(p.Draft)
	json.Unmarshal(raw, &edited)
	edited.Changes[0].Source.Plan.Allowed = edited.Changes[0].Source.Plan.Allowed[:3]
	blocked, err := reconstruction.VerifyBatch(e.Context, r, &live, edited)
	if err != nil || blocked.Changes[0].Source.Unexplained != 1 || blocked.Changes[0].Source.Ready() {
		t.Fatal(err, blocked)
	}
	if _, err = reconstruction.ApplyBatch(r, live, blocked); err == nil {
		t.Fatal("unexplained difference applied")
	}
	edited.Changes[0].Goal = strings.Replace(c.Goal, "return 2", "return 3", 1)
	if _, err = reconstruction.VerifyBatch(e.Context, r, &live, edited); err == nil {
		t.Fatal("stale allowances accepted")
	}
	fresh, err := reconstruction.Reverify(e.Context, r, p)
	if err != nil {
		t.Fatal(err)
	}
	result, err := project.DecideReviewed(r, p, &fresh, "accept", reconstruction.ApplyBatch)
	if err != nil || result.Status != "accepted" {
		t.Fatal(result, err)
	}
	after, err := project.Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	for _, change := range p.Changes {
		if suite, err := reconstruction.ReadChallenge(r, &after, change.Node); err != nil || suite.Hash != change.Source.ChallengeSHA {
			t.Fatal("suite missing after acceptance", err)
		}
		n := after.Project.Nodes[change.Node]
		if after.Project.Intents[n.Intent] != change.Source.Intent || after.Project.Implementations[n.Implementation].Digest != change.ProposedID || after.Project.Commits[p.ID].Applied[change.Node] != n.Revision {
			t.Fatal("incorrect applied state", n)
		}
	}
	history, err := reconstruction.ReadEvidence(r, s.Project.ID)
	if err != nil || len(history[c.Node]) != 1 || history[c.Node][0].Samples.Mismatches != 4 {
		t.Fatal(err, history)
	}
}
