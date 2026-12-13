package repl

import (
	"encoding/json"
	"strings"
	"testing"

	"skyra/typesys-prototype/act"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestConversation(t *testing.T) {
	h := capabilities.Readers()
	r, err := Boot(node.Node{Directory: t.TempDir(), Goal: "review", Executables: []string{"ls", "cat"}}, h)
	if err != nil {
		t.Fatal(err)
	}
	trace := r.NewTrace()
	calls := 0
	exec := func(e node.Exec) node.Observation {
		calls++
		switch e.Argv[0] {
		case "ls":
			return node.Observation{Origin: "archive", Stdout: "first\nJudge.go\nlast\nprivate\n"}
		case "cat":
			if len(e.Origins) != 2 || e.Origins[1] != "archive" || e.Argv[1] != "Judge.go" {
				t.Fatal(e)
			}
		case "judge":
			if e.Argv[3] != "first\nJudge.go\nlast" || !strings.HasSuffix(e.Argv[1], ".stdout[1:3])") {
				t.Fatal(e)
			}
			return node.Observation{Stdout: `{"verdict":"unsure","reason":"conflicting_evidence","evidence":"Judge.go"}`}
		}
		return node.Observation{}
	}
	for i, src := range []string{
		`rt=runtime
a=create("archive")
b=create("archive")
r=tools.ls("archive")
hits=find(r.stdout,"judge",ignore_case=True,context=1)
if len(hits)!=1 or hits[0].line.text!="2" or hits[0].index.text!="1": fail("search")
inspect(hits)
hold(tools.cat(hits[0].match))
v=judge(hits[0].context,goal="consistent?")
if v.reason.text!="conflicting_evidence" or rt.remaining_calls!=29: fail("judge")
for i in range(40):
    if not rt.remaining_calls: break
    hold(tools.ls("archive"))`,
		`if rt.remaining_calls!=32: fail("reset")
hold(tools.ls("archive"))
judge(r.stdout[0:3],goal="consistent?")
if rt.remaining_calls!=30: fail("count")`,
	} {
		asks := 0
		_, err := trace.Record(r, "review", images.Driver{Exec: exec, Ask: func(_, delta string) (string, error) {
			asks++
			if asks == 1 {
				raw, _ := json.Marshal(map[string]string{"program": src})
				return string(raw), nil
			}
			if strings.Contains(delta, "private") || !strings.Contains(delta, `"reason":"conflicting_evidence"`) {
				t.Fatal(i, delta)
			}
			return `{"message":"ready"}`, nil
		}})
		if err != nil || asks != 2 {
			t.Fatal(err, asks)
		}
	}
	f := r.Snapshot()
	literals, results := 0, 0
	for n, v := range f.Held {
		if f.Authored[n] != "" && v == "archive" {
			literals++
		}
		if m, ok := v.(map[string]any); ok && m["stdout"] == "first\nJudge.go\nlast\nprivate\n" {
			results++
		}
	}
	if calls != 34 || literals != 3 || results != 31 {
		t.Fatal(calls, literals, results)
	}
	if _, err := trace.Replay(Image(h), capabilities.Command); err != nil {
		t.Fatal(err)
	}
}

func TestReasons(t *testing.T) {
	for _, tt := range []struct {
		raw     string
		success bool
		reason  string
		offset  int
	}{
		{`{"verdict":"unsure","reason":"insufficient_evidence"}`, true, "insufficient_evidence", -1},
		{`{"verdict":"unsure","reason":"ambiguous_goal","evidence":"quote"}`, true, "ambiguous_goal", 2},
		{`{"verdict":"unsure","reason":"execution_error"}`, true, "invalid_response", -1},
		{`{"verdict":"satisfied","evidence":"fiction"}`, true, "invalid_response", -1},
		{`{"verdict":"satisfied","evidence":"quote"}`, true, "", 2},
		{"", false, "execution_error", -1},
	} {
		v, offset := act.ValidateVerdict(tt.raw, "a quote", tt.success)
		if v.Reason != tt.reason || offset != tt.offset {
			t.Fatal(tt, v, offset)
		}
	}
}
