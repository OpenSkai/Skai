package references

import (
	"encoding/json"
	"reflect"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	"skyra/typesys-prototype/experiment/node"
	"strings"
	"testing"
)

func TestRevisionsAndPrivateInspection(t *testing.T) {
	r, err := images.Boot(node.Node{Goal: "draft", Directory: "."}, Think())
	if err != nil {
		t.Fatal(err)
	}
	trace := r.NewTrace()
	calls := 0
	d := images.Driver{
		Exec: func(node.Exec) node.Observation { t.Fatal("unexpected effect"); return node.Observation{} },
		Ask: func(system, delta string) (string, error) {
			if strings.Contains(delta, "$C") || strings.Contains(delta, "$context") {
				t.Fatal("leaked inspector", delta)
			}
			calls++
			switch calls {
			case 1:
				return `{"program":"if spec != None: fail('expected None')\nspec = create('alpha')"}`, nil
			case 3:
				return `{"program":"if spec.text != 'alpha': fail('expected alpha')\nspec = create('beta')"}`, nil
			default:
				return `{"message":"Read $spec"}`, nil
			}
		}}
	var first *Context
	from := 1
	for i := 1; i <= 2; i++ {
		if _, err := trace.Record(r, "write", d); err != nil {
			t.Fatal(err)
		}
		before := r.Snapshot()
		c := Capture(r, from, i)
		if !reflect.DeepEqual(c, Capture(r, from, i)) || !reflect.DeepEqual(before, r.Snapshot()) {
			t.Fatal("inspection changed runtime")
		}
		if len(c.Variables) != 1 || c.Variables[0].Name != "spec" {
			t.Fatal(c)
		}
		if i == 1 {
			first = c
		} else if c.Ref != "$C2" || c.Variables[0].Ref != "$5" || len(c.Held) != 2 || c.Held[1].Text != "beta" {
			t.Fatal(c)
		}
		from = c.Next
	}
	if first.Ref != "$C1" || first.Variables[0].Ref != "$3" || first.Held[2].Text != "alpha" {
		t.Fatal(first)
	}
	replay, err := trace.Replay(Think())
	if err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(Capture(replay, 1, 2))
	b, _ := json.Marshal(Capture(r, 1, 2))
	if string(a) != string(b) {
		t.Fatal("replay changed inspector")
	}
}
