package thinktree

import (
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	plan "skyra/typesys-prototype/experiment/80-plan-from-spec"
	"skyra/typesys-prototype/experiment/node"
	"strings"
	"testing"
)

func TestWorkspaceDraft(t *testing.T) {
	r, err := images.Boot(node.Node{Goal: "plan", Directory: "/project", Executables: []string{"ls"}}, Think())
	if err != nil {
		t.Fatal(err)
	}
	trace := r.NewTrace()
	round := 0
	const draft = `{"tree":{"goal":"Inspect project","directory":".","image":"think","executables":["ls"],"children":[{"goal":"Inventory data","directory":"data","image":"act","executables":["ls"]}]}}`
	d := images.Driver{
		Exec: func(e node.Exec) node.Observation {
			if e.Directory != "/project" || e.Argv[0] != "ls" {
				t.Fatal(e)
			}
			return node.Observation{Stdout: "data\n"}
		},
		Ask: func(system, delta string) (string, error) {
			round++
			switch round {
			case 1:
				return `{"program":"if tree != None: fail('missing declaration')\ntools.ls()"}`, nil
			case 2:
				if !strings.Contains(delta, "data") {
					t.Fatal(delta)
				}
				return strings.Replace(draft, `"data"`, `"../data"`, 1), nil
			case 3:
				if !strings.Contains(delta, "Tree rejected") {
					t.Fatal(delta)
				}
				return draft, nil
			case 4:
				if !strings.Contains(delta, "directory: data") {
					t.Fatal(delta)
				}
			case 5:
				return strings.Replace(draft, "Inventory data", "Inventory data files", 1), nil
			}
			return `{"message":"Review $tree"}`, nil
		},
	}
	for _, msg := range []string{"plan", "revise"} {
		if _, err = trace.Record(r, msg, d); err != nil {
			t.Fatal(err)
		}
	}
	if round != 6 {
		t.Fatal(round)
	}
	f := r.Snapshot()
	for n, want := range map[int]string{5: "Inventory data", 7: "Inventory data files"} {
		text, ok := f.Held[n].(string)
		if !ok {
			t.Fatal(f.Held)
		}
		tree, err := plan.Load([]byte(text))
		if err != nil || tree.Children[0].Goal != want || tree.Children[0].Directory != "data" {
			t.Fatal(text, err)
		}
	}
	if _, err := trace.Replay(Think()); err != nil {
		t.Fatal(err)
	}
}
