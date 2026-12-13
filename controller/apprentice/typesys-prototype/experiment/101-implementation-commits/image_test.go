package batches

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	gate "skyra/typesys-prototype/experiment/100-evidence-gate"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	commits "skyra/typesys-prototype/experiment/94-tree-commits"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestDraftAcrossTurns(t *testing.T) {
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
	core, err := gate.Boot(e.Node, e.Human)
	if err != nil {
		t.Fatal(err)
	}
	e.Generate = func(_, input string) (string, error) {
		name := "A"
		if strings.Contains(input, "func B(") {
			name = "B"
		}
		return "func " + name + "(s string) int {return len([]byte(s))}", nil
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
	run("rows=tools.conversion.candidates().nodes\na=tools.conversion.reconstruct(rows[0])\nd=tools.conversion.draft()\nd.include(a)\nd.propose('review')", "Native Go is off")
	e.Native = true
	run("b=tools.conversion.reconstruct(rows[1])\nd.include(b)\ncheck=tools.conversion.verify(a)\nd.include(check)\nreceipt=d.propose('review together')", `"status":"pending"`)
	if len(cards) != 1 || len(cards[0].Changes) != 2 || cards[0].Batch == "" {
		t.Fatal(cards)
	}
	run("d.include(a)", "already proposed")
	run("tools.conversion.draft().include(a.candidate)", "whole reconstruction")
}
