package evidence

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestExplain(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	src := `package demo
type Handle struct{}
 // AttrNames lists the attributes.
func (h Handle) AttrNames()[]string{return nil}
 // Count returns bytes.
func Count(s string) int{return len(s)}
 // Other uses an unavailable helper.
func Other(s string) int{return helper(s)}
func helper(s string) int{return len(s)}
`
	if err = root.WriteFile("demo.go", []byte(src), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := project.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = project.Save(root, s); err != nil {
		t.Fatal(err)
	}
	h := capabilities.All()
	n := node.Node{Goal: "inspect", Directory: root.Name(), Executables: []string{"ls", "cat"}}
	core, err := Boot(n, h)
	if err != nil {
		t.Fatal(err)
	}
	var e Effects
	e.Human = h
	e.Node = n
	e.Versioned = true
	program := `a=tools.capabilities.help("conversion")
b=tools.conversion.help()
if a.stdout.text!=b.stdout.text or "Conversion · 98" not in b.stdout.text: fail("help mismatch")
blocked=tools.conversion.blocked()
inspect(blocked.nodes)
inspect(tools.conversion.status().blockers)
sample=tools.conversion.samples()
if sample.total.text!="5470":fail("sample count")
hit=find(create("needle"),"needle")[0]
if dir(hit)!=["context","index","line","lines","match","text"] or hit.match.text!="needle":fail("search attributes")
inspect(hit.match)
`
	calls := 0
	_, err = core.Run("probe", images.Driver{Exec: e.Exec, Ask: func(_, delta string) (string, error) {
		calls++
		if calls == 1 {
			raw, _ := json.Marshal(map[string]string{"program": program})
			return string(raw), nil
		}
		for _, want := range []string{"method requires receiver support", "undefined: helper", "no saved intent", "ineligible_reason", "edge_cases", "needle"} {
			if !strings.Contains(delta, want) {
				t.Errorf("missing %q in %s", want, delta)
			}
		}
		if strings.Contains(delta, "refused") || strings.Contains(delta, "search attributes") {
			t.Fatal(delta)
		}
		return `{"message":"done"}`, nil
	}})
	if err != nil || calls != 2 {
		t.Fatal(err, calls)
	}
}
