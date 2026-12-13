package selective

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	refs "skyra/typesys-prototype/experiment/82-think-references"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly"
)

func program(src string) string {
	b, _ := json.Marshal(map[string]string{"program": src})
	return string(b)
}

func TestSelective(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "session"), 0755); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{"session/s.go": "package session\n// Restore recovers the prior session.\nfunc Restore() {}\n// secret\n", "other.go": "package other\nfunc Restore(){}"} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
	}
	n := node.Node{Directory: dir, Goal: "review", Executables: []string{"ls", "cat"}}
	r, err := Boot(n, capabilities.Readers())
	if err != nil {
		t.Fatal(err)
	}
	shell, err := readonly.Open(n)
	if err != nil {
		t.Fatal(err)
	}
	defer shell.Close()
	calls := 0
	effects := Effects{Node: n, Ask: func(system, delta string) (string, error) {
		calls++
		var request map[string]string
		if err := json.Unmarshal([]byte(delta), &request); err != nil || len(request) != 2 || request["goal"] != "recovery?" || request["context"] != "Restore recovers the prior session." || strings.Contains(system, dir) {
			t.Fatal(err, system, delta)
		}
		return `{"verdict":"satisfied","evidence":"recovers the prior session"}`, nil
	}}
	asks := 0
	trace := r.NewTrace()
	result, err := trace.Record(r, "private conversation", images.Driver{
		Exec: func(e node.Exec) node.Observation {
			if e.Argv[0] == "cat" {
				return shell.Exec(e)
			}
			return effects.Exec(e)
		},
		Ask: func(_, delta string) (string, error) {
			asks++
			if strings.Contains(delta, "secret") || strings.Contains(delta, "other.go") {
				t.Fatal("leaked", delta)
			}
			switch asks {
			case 1:
				return program(`focus("session")
matches=tools.tree("Restore")
if len(matches.nodes)!=1: fail("scope")
item=matches.nodes[0]
v=judge(item.intent,goal="recovery?")
if v.verdict.text=="satisfied":
    code=hold(tools.cat(item.path))
else:
    fail("verdict")`), nil
			case 2:
				if strings.Contains(delta, "recovers") || !strings.Contains(delta, `"verdict":"satisfied"`) || !strings.Contains(delta, `"lines":4`) || !strings.Contains(delta, `focus="session"`) {
					t.Fatal(delta)
				}
				return program(`inspect(code.stdout,start=2,count=1)
inspect(v.evidence)`), nil
			case 3:
				if !strings.Contains(delta, "func Restore") || !strings.Contains(delta, "recovers the prior session") || !strings.Contains(delta, `"next":3`) {
					t.Fatal(delta)
				}
			}
			return `{"message":"ready"}`, nil
		}})
	if err != nil || result.Message != "ready" || calls != 1 || asks != 3 {
		t.Fatal(err, result, calls, asks)
	}
	human, _ := json.Marshal(refs.Capture(r, 1, 1))
	if !strings.Contains(string(human), "secret") || !strings.Contains(string(human), `"source":"judge"`) {
		t.Fatal(string(human))
	}
	image := Image(capabilities.Readers())
	if _, err = trace.Replay(image, capabilities.Command); err != nil {
		t.Fatal(err)
	}
}
func TestNoEvidenceAndNoGrant(t *testing.T) {
	r, err := Boot(node.Node{Directory: "."}, capabilities.Readers())
	if err != nil {
		t.Fatal(err)
	}
	asks := 0
	_, err = r.Run("question", images.Driver{Exec: func(e node.Exec) node.Observation {
		if e.Argv[0] != "judge" {
			t.Fatal(e)
		}
		return node.Observation{Stdout: `{"verdict":"satisfied","evidence":"invented"}`}
	}, Ask: func(_, delta string) (string, error) {
		asks++
		switch asks {
		case 1:
			return program(`v=judge("actual","test")`), nil
		case 2:
			if !strings.Contains(delta, `"verdict":"unsure"`) || strings.Contains(delta, "invented") || strings.Contains(delta, "actual") {
				t.Fatal(delta)
			}
			return program(`tools.tree()`), nil
		case 3:
			if !strings.Contains(delta, "refused") {
				t.Fatal(delta)
			}
		}
		return `{"message":"ready"}`, nil
	}})
	if err != nil || asks != 3 {
		t.Fatal(err)
	}
}

func TestLongLinePages(t *testing.T) {
	r, err := Boot(node.Node{Directory: ".", Executables: []string{"cat"}}, capabilities.Readers())
	if err != nil {
		t.Fatal(err)
	}
	line := strings.Repeat("é", 8000) + "LAST"
	next := 0
	calls := 0
	_, err = r.Run("read", images.Driver{Exec: func(e node.Exec) node.Observation {
		calls++
		return node.Observation{Stdout: line}
	}, Ask: func(_, delta string) (string, error) {
		if calls == 0 {
			return program(`v=hold(tools.cat("data"))
inspect(v.stdout)`), nil
		}
		if len(delta) > 9000 {
			t.Fatal("unbounded page", len(delta))
		}
		var update struct {
			Pages []struct {
				Next  int      `json:"next_offset"`
				Items []string `json:"items"`
			} `json:"inspected"`
		}
		if err := json.NewDecoder(strings.NewReader(delta)).Decode(&update); err != nil || len(update.Pages) != 1 {
			t.Fatal(err)
		}
		page := update.Pages[0]
		if len(page.Items) != 1 {
			t.Fatal("empty page")
		}
		if page.Next == 0 {
			if !strings.HasSuffix(page.Items[0], "LAST") || next+len([]rune(page.Items[0])) != 8004 {
				t.Fatal("lost text")
			}
			return `{"message":"finished"}`, nil
		}
		if page.Next <= next || strings.Contains(delta, "LAST") {
			t.Fatal(page.Next)
		}
		next = page.Next
		return program(fmt.Sprintf("inspect(v.stdout,offset=%d)", next)), nil
	}})
	if err != nil || calls != 1 || next == 0 {
		t.Fatal(err, calls, next)
	}
}
