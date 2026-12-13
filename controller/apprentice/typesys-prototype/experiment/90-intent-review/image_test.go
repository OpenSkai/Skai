package review

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	refs "skyra/typesys-prototype/experiment/82-think-references"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	selective "skyra/typesys-prototype/experiment/88-selective-context"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestProposalRoundTrip(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = root.WriteFile("demo.go", []byte("package demo\n// Restore loads state.\nfunc Restore(){}"), 0644); err != nil {
		t.Fatal(err)
	}
	s, err := project.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(root, s)
	if err != nil {
		t.Fatal(err)
	}
	n := node.Node{Directory: root.Name(), Goal: "review", Executables: []string{"ls", "cat"}}
	grants := capabilities.Readers()
	r, err := Boot(n, grants)
	if err != nil {
		t.Fatal(err)
	}
	effects := selective.Effects{Node: n, Versioned: true}
	trace := r.NewTrace()
	asks := 0
	_, err = trace.Record(r, "review", images.Driver{Exec: effects.Exec, Ask: func(_, delta string) (string, error) {
		asks++
		if asks == 1 {
			raw, _ := json.Marshal(map[string]string{"program": `t=tools.tree("Restore")
row=t.nodes[0]
draft=propose_intent(row,"Restore the most recent state.")`})
			return string(raw), nil
		}
		if !strings.Contains(delta, "intent_proposal") {
			t.Fatal(delta)
		}
		return `{"message":"review the draft"}`, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	var edit project.IntentEdit
	for _, v := range refs.Capture(r, 1, 1).Held {
		if v.Kind == "intent_proposal" {
			if err = json.Unmarshal([]byte(v.Text), &edit); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(v.Text, s.Project.Revision) {
				t.Fatal(v.Text)
			}
		}
	}
	if edit.Node == "" || edit.Revision != s.Project.Nodes[edit.Node].Revision {
		t.Fatal(edit)
	}
	before, err := project.Scan(root)
	if err != nil || before.Base != s.Base {
		t.Fatal("draft modified disk", err)
	}
	edit.Proposed = true
	accepted, err := project.ApplyIntent(root, edit)
	if err != nil || accepted.Project.Revision == s.Project.Revision {
		t.Fatal(err)
	}
	if _, err = trace.Replay(Image(grants), capabilities.Command); err != nil {
		t.Fatal(err)
	}
}
