package rebuild

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	refs "skyra/typesys-prototype/experiment/82-think-references"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestThinkCandidate(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const src = "package example\n// Count returns the byte length.\nfunc Count(s string) int { return len(s) }\n"
	if err = root.WriteFile("count.go", []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := project.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = project.Save(root, s); err != nil {
		t.Fatal(err)
	}
	n := node.Node{Goal: "review", Directory: root.Name(), Executables: []string{"ls", "cat"}}
	h := capabilities.All()
	core, err := Boot(n, h)
	if err != nil {
		t.Fatal(err)
	}
	var e Effects
	e.Node = n
	e.Human = h
	e.Versioned = true
	e.Context = context.Background()
	calls := 0
	e.Generate = func(_, input string) (string, error) {
		calls++
		if strings.Contains(input, "return len(s)") || !strings.Contains(input, "byte length") {
			t.Fatal(input)
		}
		return "func Count(s string) int {return len([]byte(s))}", nil
	}
	asks := 0
	_, err = core.Run("reconstruct Count", images.Driver{Exec: e.Exec, Ask: func(_, delta string) (string, error) {
		asks++
		if asks == 1 {
			return `{"program":"c=tools.conversion.candidates()\nrow=c.nodes[0]\ncandidate=tools.conversion.reconstruct(row)\nv=tools.conversion.verifications(row)\ninspect(v.records)"}`, nil
		}
		if !strings.Contains(delta, `"outcome":"generated"`) {
			t.Fatal(delta)
		}
		return `{"message":"Review $candidate"}`, nil
	}})
	if err != nil || calls != 1 {
		t.Fatal(err, calls)
	}
	snapshot := refs.Capture(core, 1, 1)
	found := false
	for _, v := range snapshot.Held {
		if v.Kind != "reconstruction" {
			continue
		}
		var result map[string]any
		if err = json.Unmarshal([]byte(v.Text), &result); err != nil || result["name"] != "Count" || !strings.Contains(result["original"].(string), "return len(s)") || !strings.Contains(result["candidate"].(string), "[]byte(s)") {
			t.Fatal(v)
		}
		found = true
	}
	if !found {
		t.Fatal("missing reconstruction handle", snapshot.Held)
	}
	if after, err := root.ReadFile("count.go"); err != nil || string(after) != src {
		t.Fatal(err)
	}
	e.Node.Executables = []string{"ls"}
	if result := e.Exec(node.Exec{Argv: []string{"conversion", "reconstruct", ".", "other"}}); result.Exit == 0 || calls != 1 {
		t.Fatal(result)
	}
}
