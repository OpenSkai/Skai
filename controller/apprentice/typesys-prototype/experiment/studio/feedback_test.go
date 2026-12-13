package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	"skyra/typesys-prototype/experiment/node"
	"strings"
	"testing"
)

func TestLiveTreeCommit(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, name := range []string{"a.txt", "b.txt"} {
		if err = root.WriteFile(name, []byte("sample"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := project.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = project.Save(root, s); err != nil {
		t.Fatal(err)
	}
	req := request{Mode: "think", Session: testID, Node: node.Node{Goal: "review", Directory: root.Name(), Executables: []string{"ls", "cat"}}, Text: "review"}
	var out strings.Builder
	run := func(follow string, ask func(string, string) (string, error)) {
		in, _ := json.Marshal(req)
		out.Reset()
		if err := serveRuntime(context.Background(), strings.NewReader(string(in)+"\n"+follow), &out, ask, base, nil); err != io.EOF {
			t.Fatal(err)
		}
	}
	card := func() event {
		for _, line := range strings.Split(out.String(), "\n") {
			var e event
			if json.Unmarshal([]byte(line), &e) == nil && e.Proposal != nil {
				return e
			}
		}
		t.Fatal("missing card", out.String())
		return event{}
	}
	calls := 0
	run("", func(_, delta string) (string, error) {
		calls++
		switch calls {
		case 1:
			return `{"program":"t=tools.tree()\nd=tools.conversion.draft()\nd.set_intent(t.nodes[0],'first')"}`, nil
		case 2:
			return `{"program":"d.set_intent(t.nodes[0],'revised')\nd.set_intent(t.nodes[1],'second')\np=d.propose('review files')"}`, nil
		case 3:
			if !strings.Contains(delta, "pending") || strings.Contains(delta, "proposedID") {
				t.Fatal(delta)
			}
			p := card().Proposal
			if len(p.Changes) != 2 || p.Changes[0].Goal != "revised" {
				t.Fatal(p)
			}
			if d, err := project.Decide(root, *p, "accept"); err != nil || d.Status != "accepted" {
				t.Fatal(d, err)
			}
			return `{"program":"tools.cat.help()"}`, nil
		case 4:
			if !strings.Contains(delta, `"status":"accepted"`) {
				t.Fatal(delta)
			}
			return `{"program":"fresh=tools.tree()\ninspect(fresh.nodes)"}`, nil
		default:
			if !strings.Contains(delta, "revised") || strings.Contains(delta, "Tree proposal decisions") {
				t.Fatal(delta)
			}
			return `{"message":"done"}`, nil
		}
	})
	if calls != 5 {
		t.Fatal(calls)
	}
	req.Resume = true
	second := false
	run(`{"text":"resume"}`, func(_, delta string) (string, error) {
		if strings.Contains(delta, "Tree proposal decisions") {
			t.Fatal(delta)
		}
		if !second {
			second = true
			return `{"program":"next_tree=tools.tree()\nother=tools.conversion.draft()\nother.set_intent(next_tree.nodes[0],'alternative')\nother.propose('alternate intent')"}`, nil
		}
		return `{"message":"restored"}`, nil
	})
	if d := card().Decision; d == nil || d.Status != "accepted" {
		t.Fatal(d)
	}

	var pending *project.Proposal
	for _, line := range strings.Split(out.String(), "\n") {
		var e event
		if json.Unmarshal([]byte(line), &e) == nil && e.Proposal != nil && e.Decision == nil {
			pending = e.Proposal
		}
	}
	if pending == nil {
		t.Fatal("missing pending proposal")
	}
	// Reopening the conversation should list exactly the undecided receipt
	// without replaying publications or consuming decision feedback.
	probes := 0
	run(`{"text":"what is pending?"}`, func(_, delta string) (string, error) {
		probes++
		if probes == 1 {
			return `{"program":"reviews=tools.conversion.pending()"}`, nil
		}
		if !strings.Contains(delta, pending.ID) || !strings.Contains(delta, `"ref":"$`) || !strings.Contains(delta, `"count":1`) || !strings.Contains(delta, "alternate intent") {
			t.Fatal(delta)
		}
		return `{"message":"one pending"}`, nil
	})
	if probes != 2 {
		t.Fatal(probes)
	}
	if _, err := project.Decide(root, *pending, "reject"); err != nil {
		t.Fatal(err)
	}
	probes = 0
	run(`{"text":"after rejection"}`, func(_, delta string) (string, error) {
		probes++
		if probes == 2 {
			if !strings.Contains(delta, `"proposals":[]`) {
				t.Fatal(delta)
			}
			return `{"message":"acknowledged"}`, nil
		}
		_, update, found := strings.Cut(delta, "Tree proposal decisions (data)")
		if !found || !strings.Contains(update, pending.ID) || !strings.Contains(update, `"status":"rejected"`) || strings.Contains(update, "accepted") {
			t.Fatal(delta)
		}
		return `{"program":"tools.conversion.pending()"}`, nil
	})
}

func TestIdleAcceptanceAfterRestart(t *testing.T) {
	base := t.TempDir()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err = root.WriteFile("file", []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := project.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = project.Save(root, s); err != nil {
		t.Fatal(err)
	}
	req := request{Mode: "think", Session: testID, Node: node.Node{Goal: "review", Directory: root.Name(), Executables: []string{"ls", "cat"}}, Text: "review"}
	var out strings.Builder
	run := func(follow string, ask func(string, string) (string, error)) error {
		in, _ := json.Marshal(req)
		out.Reset()
		return serveRuntime(context.Background(), strings.NewReader(string(in)+"\n"+follow), &out, ask, base, nil)
	}
	calls := 0
	err = run("", func(_, delta string) (string, error) {
		calls++
		if calls == 1 {
			return `{"program":"files=tools.tree()\nd=tools.conversion.draft()\nd.set_intent(files.nodes[0],'expected')\nd.propose('review')"}`, nil
		}
		return `{"message":"pending"}`, nil
	})
	if err != io.EOF {
		t.Fatal(err)
	}
	var p *project.Proposal
	for _, line := range strings.Split(out.String(), "\n") {
		var e event
		if json.Unmarshal([]byte(line), &e) == nil && e.Proposal != nil {
			p = e.Proposal
		}
	}
	if p == nil {
		t.Fatal(out.String())
	}
	req.Resume = true
	wake := `{"wake":"` + p.ID + `"}`
	silent := func(string, string) (string, error) { t.Fatal("unexpected provider call"); return "", nil }
	if err = run(wake, silent); err == nil || err == io.EOF {
		t.Fatal("woke without acceptance")
	}
	if _, err = project.Decide(root, *p, "accept"); err != nil {
		t.Fatal(err)
	}
	if err = run("", silent); err != io.EOF {
		t.Fatal(err)
	}
	calls = 0
	err = run(wake, func(_, delta string) (string, error) {
		calls++
		if !strings.Contains(delta, "Runtime event.") || !strings.Contains(delta, p.ID) || !strings.Contains(delta, `"status":"accepted"`) || !strings.Contains(delta, "files") {
			t.Fatal(delta)
		}
		return `{"message":"continued"}`, nil
	})
	if err != io.EOF || calls != 1 {
		t.Fatal(err, calls)
	}
	if err = run("", silent); err != io.EOF {
		t.Fatal(err)
	}
	if strings.Count(out.String(), `"kind":"user"`) != 1 || !strings.Contains(out.String(), `"delivered":["`+p.ID+`"]`) || !strings.Contains(out.String(), "continued") {
		t.Fatal(out.String())
	}
	if err = run(wake, silent); err == nil || err == io.EOF {
		t.Fatal("duplicate wake")
	}
}
