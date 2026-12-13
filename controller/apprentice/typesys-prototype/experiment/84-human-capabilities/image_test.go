package humanthink

import (
	"encoding/json"
	"strings"
	"testing"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	plan "skyra/typesys-prototype/experiment/80-plan-from-spec"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestPlanningDoesNotGrantExecution(t *testing.T) {
	human, err := capabilities.New([]string{"ls", "grep"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Boot(node.Node{Goal: "search", Directory: ".", Executables: []string{"ls"}}, human)
	if err != nil {
		t.Fatal(err)
	}
	const draft = `{"tree":{"goal":"Search notes","image":"act","directory":".","executables":["grep"]}}`
	calls, asks := 0, 0
	trace := r.NewTrace()
	result, err := trace.Record(r, "search", images.Driver{
		Exec: func(e node.Exec) node.Observation {
			calls++
			if e.Argv[0] != "capabilities" {
				t.Fatal("unexpected executable", e)
			}
			return human.Exec(e)
		},
		Ask: func(system, delta string) (string, error) {
			asks++
			switch asks {
			case 1:
				return `{"program":"caps=tools.capabilities()"}`, nil
			case 2:
				var list []capabilities.Entry
				data := r.Snapshot().Held[4].(map[string]any)["stdout"].(string)
				if err := json.Unmarshal([]byte(data), &list); err != nil || len(list) != 2 || list[0].Name != "grep" || list[0].Flags["n"] == "" {
					t.Fatal(data)
				}
				return `{"program":"tools.grep(\"word\",\"file\")"}`, nil
			case 3:
				if !strings.Contains(delta, "refused") {
					t.Fatal(delta)
				}
				return strings.Replace(draft, "grep", "cat", 1), nil
			case 4:
				if !strings.Contains(delta, "outside the human") {
					t.Fatal(delta)
				}
				return draft, nil
			case 5:
				if !strings.Contains(delta, "executables: [grep]") {
					t.Fatal(delta)
				}
			}
			return `{"message":"Review $tree"}`, nil
		}})
	if err != nil || calls != 1 || asks != 5 || result.Message != "Review $tree" {
		t.Fatal(err, calls, asks, result)
	}
	if _, err := trace.Replay(Think(human), capabilities.Command); err != nil {
		t.Fatal(err)
	}
}

func TestHumanBoundary(t *testing.T) {
	none, err := capabilities.ParseAllow("--allow=")
	if err != nil || none.List() != "[]\n" {
		t.Fatal(err, none.List())
	}
	if _, err = Boot(node.Node{Executables: []string{"ls"}}, none); err == nil {
		t.Fatal("overgrant")
	}
	if _, err = capabilities.New([]string{"bash"}); err == nil {
		t.Fatal("unknown grant")
	}
	if none.Exec(node.Exec{Argv: []string{"capabilities", "ls"}}).Exit == 0 {
		t.Fatal("allowed operand")
	}
	loader := plan.NewLoaderFor(none, func() (plan.Session, error) { t.Fatal("model invoked"); return plan.Session{}, nil })
	raw := []byte("goal: test\nimage: act\ndirectory: .\nexecutables: [cat]")
	if _, err := loader.RunTree(raw, "missing"); err == nil || !strings.Contains(err.Error(), "outside the human") {
		t.Fatal(err)
	}
}
