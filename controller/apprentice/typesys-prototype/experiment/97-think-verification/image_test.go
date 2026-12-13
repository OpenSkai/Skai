package verification

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestLoop(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err = r.MkdirAll("experiment/studio", 0755); err != nil {
		t.Fatal(err)
	}
	write := func(path, text string) {
		t.Helper()
		if err := r.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example\ngo 1.25\n")
	const source = "package example\n// Count returns the byte length.\nfunc Count(s string) int {return len(s)}\n"
	write("count.go", source)
	write("experiment/studio/main.go", "package main\nimport \"example\"\nvar runtimeVersion string\nfunc main(){println(example.Count(runtimeVersion))}\n")
	s, err := project.Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = project.Save(r, s); err != nil {
		t.Fatal(err)
	}
	n := node.Node{Goal: "verify", Directory: r.Name(), Executables: []string{"ls", "cat"}}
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
	attempts := 0
	e.Generate = func(_, input string) (string, error) {
		attempts++
		if attempts == 1 {
			return "func Count(s string) int {return 0}", nil
		}
		return "func Count(s string) int {return len([]byte(s))}", nil
	}
	program := func(src string, want string) {
		t.Helper()
		calls := 0
		_, err := core.Run("continue", images.Driver{Exec: e.Exec, Ask: func(_, delta string) (string, error) {
			calls++
			if calls == 1 {
				b, _ := json.Marshal(map[string]string{"program": src})
				return string(b), nil
			}
			if !strings.Contains(delta, want) {
				t.Errorf("expected %s in %s", want, delta)
			}
			return `{"message":"done"}`, nil
		}})
		if err != nil || calls != 2 {
			t.Fatal(err, calls)
		}
	}
	program("row=tools.conversion.candidates().nodes[0]\na=tools.conversion.reconstruct(row)\ntools.conversion.verify(a)", "Native Go is off")
	e.Native = true
	program("bad=tools.conversion.verify(a)", `"status":"divergent"`)
	program("tools.conversion.build(bad)", "build needs a matched")
	program("tools.conversion.verify(a.candidate)", "whole reconstruction")
	program("b=tools.conversion.reconstruct(row)\ncheck=tools.conversion.verify(b)", `"status":"matched"`)
	program("built=tools.conversion.build(check)", `"status":"built"`)
	program("events=tools.conversion.verifications(row)\ninspect(events.records)", `"outcome":"built"`)
	write("extra.go", "package example\n")
	program("tools.conversion.build(check)", "module changed")
	if attempts != 2 {
		t.Fatal(attempts)
	}
	if b, err := r.ReadFile("count.go"); err != nil || string(b) != source {
		t.Fatal("source changed")
	}
}
