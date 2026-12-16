package act

import (
	"strings"
	"testing"
)

// files is a fake directory: what ls and cat see.
var files = map[string]string{"a.txt": "milk\nbread\n", "b.txt": "eggs\nflour\n", "c.txt": "tea\n"}

// fake is a driver that checks nothing and runs ls and cat over files.
type fake struct{ steps []string }

func (f *fake) Act(step string, argv []string) (map[string]any, error) {
	f.steps = append(f.steps, step)
	out := map[string]any{"exit": "0", "stdout": "", "stderr": ""}
	switch argv[0] {
	case "ls":
		out["stdout"] = "a.txt\nb.txt\nc.txt\n"
	case "cat":
		for _, p := range argv[1:] {
			s, ok := files[p[strings.LastIndex(p, "/")+1:]]
			if !ok {
				out["exit"], out["stderr"] = "1", "cat: "+p+": No such file or directory\n"
				continue
			}
			out["stdout"] = out["stdout"].(string) + s
		}
	}
	return out, nil
}

// Delegate returns a child's return, in 72's shape, as if the child had found b.txt.
func (f *fake) Delegate(step string) (map[string]any, error) {
	f.steps = append(f.steps, step)
	return map[string]any{"child_id": "child-2", "outcome": "done", "status": "completed",
		"evidence": "eggs\nflour\n", "answers": []any{map[string]any{"goal": "which file", "value": "b.txt"}}}, nil
}

// frame is 67's shape: $1 is the goal, then each tool.
func frame() *Frame {
	return &Frame{
		Held: map[int]any{1: []any{
			"which file in this directory mentions eggs:\n/t/m",
			map[string]any{"name": "ls", "flags": []any{"-a  include entries whose names begin with a dot"}},
			map[string]any{"name": "cat", "flags": []any{}},
		}},
		Next:  2,
		Tools: map[string]string{"ls": "$1[2].name", "cat": "$1[3].name"},
	}
}

const eggs = `
goal = received[0]
d = goal.lines()[1]
listing = tools.ls(d)
for name in listing.stdout.lines():
    r = tools.cat(d + name)
    if words(r.stdout, "eggs"):
        done(r.exit, words(goal, "which file"), name)
give_up()
`

func TestEggsRecordsSteps(t *testing.T) {
	f, c := frame(), &fake{}
	e := Run(f, eggs, c)
	if e.Kind != "done" {
		t.Fatalf("end %+v", e)
	}
	want := []string{
		"$2 := $1[2].name\n$3 := $1[1][2]\nfinal: act: $2 $3",
		"$5 := $1[3].name\n$6 := $1[1][2]\n$7 := $4.stdout[1]\nfinal: act: $5 $6+$7",
		"$9 := $1[3].name\n$10 := $1[1][2]\n$11 := $4.stdout[2]\nfinal: act: $9 $10+$11",
	}
	if strings.Join(e.Steps, "\n\n") != strings.Join(want, "\n\n") {
		t.Fatalf("steps:\n%s", strings.Join(e.Steps, "\n\n"))
	}
	if final := "$13 := $12.exit\n$14 := $1[1] / \"which file\"\n$15 := $4.stdout[2]\nfinal: return: done $13 $14 $15"; e.Final != final {
		t.Fatalf("final:\n%s", e.Final)
	}
	if f.Next != 16 || e.Calls != 3 {
		t.Fatalf("next %d, calls %d", f.Next, e.Calls)
	}
}

// A run is its program: the same program over the same arrivals writes the same lines.
func TestReplayWritesTheSameLines(t *testing.T) {
	a, b := Run(frame(), eggs, &fake{}), Run(frame(), eggs, &fake{})
	if strings.Join(a.Steps, "|") != strings.Join(b.Steps, "|") || a.Final != b.Final {
		t.Fatal("two runs differ")
	}
}

// One call gathers many files into one arrival, and one answer covers it.
func TestOneCallOneAnswer(t *testing.T) {
	e := Run(frame(), `
d = received[0].lines()[1]
names = tools.ls(d).stdout.lines()
r = tools.cat(*[d + n for n in names])
done(r.exit, words(received[0], "which file"), r.stdout)
`, &fake{})
	if e.Kind != "done" || !strings.HasSuffix(e.Steps[1], "final: act: $5 $6+$7 $6+$8 $6+$9") {
		t.Fatalf("%+v", e)
	}
}

func TestFlagFromDescription(t *testing.T) {
	e := Run(frame(), `tools.ls(words(received[1].flags[0], "-a"), received[0].lines()[1])`, &fake{})
	if e.Kind != "continue" || e.Steps[0] != "$2 := $1[2].name\n$3 := $1[2].flags[1] / \"-a\"\n$4 := $1[1][2]\nfinal: act: $2 $3 $4" {
		t.Fatalf("%+v", e)
	}
}

func TestRefusals(t *testing.T) {
	for _, c := range []struct{ name, program, code string }{
		{"literal argument", `tools.cat("/t/m/b.txt")`, "literal"},
		{"plain text argument", `tools.cat(received[0].text)`, "literal"},
		{"handle plus string", `tools.cat(received[0].lines()[1] + "b.txt")`, "literal"},
		{"literal answer", `done(received[0], received[0], "b.txt")`, "literal"},
		{"unpaired answer", `done(received[0], received[0])`, "item"},
		{"tool not held", `tools.rm(received[0])`, "starlark"},
		{"no load", `load("os.star", "x")`, "starlark"},
		{"runaway loop", "def f():\n    for i in range(100000000):\n        pass\nf()", "steps"},
		{"call cap", "d = received[0].lines()[1]\nfor i in range(40):\n    tools.ls(d)", "calls"},
	} {
		e := Run(frame(), c.program, &fake{})
		if e.Kind != "refused" || e.Refusal.Code != c.code {
			t.Errorf("%s: %+v %v", c.name, e, e.Refusal)
		}
	}
}

// Calls before a refusal stand: they ran and are recorded.
func TestCallsBeforeARefusalStand(t *testing.T) {
	f := frame()
	e := Run(f, "d = received[0].lines()[1]\ntools.ls(d)\ntools.cat(\"x\")", &fake{})
	if e.Kind != "refused" || len(e.Steps) != 1 || f.Held[4] == nil || e.Line != 3 {
		t.Fatalf("%+v", e)
	}
}

// A program is a script run once, not a module: a top-level name may be bound again (act-0.2).
func TestTopLevelReassign(t *testing.T) {
	e := Run(frame(), "last = None\nfor l in received[0].lines():\n    last = l\ndone(last, last, last)", &fake{})
	if e.Kind != "done" {
		t.Fatalf("%+v %v", e, e.Refusal)
	}
}

// parent is a delegate frame: it holds both tools, and may only make children.
func parent() *Frame {
	f := frame()
	f.Kind, f.Tools = "delegate", nil
	return f
}

func TestDelegateRecordsTheDelegation(t *testing.T) {
	f, c := parent(), &fake{}
	e := Run(f, `
goal = received[0]
r = delegate(goal, [received[2]], details=[goal.lines()[1]])
if r.status.text == "completed":
    done(r.evidence, words(goal, "which file"), r.answers[0].value)
`, c)
	if e.Kind != "done" || e.Calls != 1 {
		t.Fatalf("%+v %v", e, e.Refusal)
	}
	if e.Steps[0] != "$2 := $1[1]\n$3 := $1[1][2]\n$4 := $1[3]\nfinal: delegate: $2 $3 $4" {
		t.Fatalf("step:\n%s", e.Steps[0])
	}
	if e.Final != "$6 := $5.evidence\n$7 := $1[1] / \"which file\"\n$8 := $5.answers[1].value\nfinal: return: done $6 $7 $8" {
		t.Fatalf("final:\n%s", e.Final)
	}
}

// The kind decides the names: a delegate program cannot name a tool, an act program cannot delegate.
func TestKindBindsNames(t *testing.T) {
	if e := Run(parent(), `tools.ls(received[0])`, &fake{}); e.Kind != "refused" || !strings.Contains(e.Refusal.Why, "undefined: tools") {
		t.Errorf("delegate frame named a tool: %+v %v", e, e.Refusal)
	}
	if e := Run(frame(), `delegate(received[0], [received[2]])`, &fake{}); e.Kind != "refused" || !strings.Contains(e.Refusal.Why, "undefined: delegate") {
		t.Errorf("act frame delegated: %+v %v", e, e.Refusal)
	}
}

func TestDelegateRefusals(t *testing.T) {
	for _, c := range []struct{ name, program, code string }{
		{"literal goal", `delegate("find eggs", [received[2]])`, "literal"},
		{"tools not a list", `delegate(received[0], received[2])`, "literal"},
		{"literal tool", `delegate(received[0], ["cat"])`, "literal"},
		{"call cap", "for i in range(40):\n    delegate(received[0], [received[2]])", "calls"},
	} {
		if e := Run(parent(), c.program, &fake{}); e.Kind != "refused" || e.Refusal.Code != c.code {
			t.Errorf("%s: %+v %v", c.name, e, e.Refusal)
		}
	}
}

func TestDocByKind(t *testing.T) {
	if d := Doc(parent()); !strings.Contains(d, "delegate(g, [t, ...]") || strings.Contains(d, "tools.") {
		t.Fatal(d)
	}
	if d := Doc(frame()); strings.Contains(d, "delegate(") {
		t.Fatal(d)
	}
}

// A while loop runs, bounded as any loop is: by the call cap and the step bound (act-0.5).
func TestWhileIsBounded(t *testing.T) {
	if e := Run(frame(), "d = received[0].lines()[1]\nn = 0\nwhile n < 2:\n    tools.ls(d)\n    n += 1\ngive_up()", &fake{}); e.Kind != "give-up" || e.Calls != 2 {
		t.Errorf("%+v %v", e, e.Refusal)
	}
	if e := Run(frame(), "d = received[0].lines()[1]\nwhile True:\n    tools.ls(d)", &fake{}); e.Kind != "refused" || e.Refusal.Code != "calls" {
		t.Errorf("%+v %v", e, e.Refusal)
	}
}

func TestDocNamesOnlyTheFramesTools(t *testing.T) {
	d := Doc(frame())
	if !strings.Contains(d, "tools.ls(") || !strings.Contains(d, "tools.cat(") || strings.Contains(d, "tools.rm") {
		t.Fatal(d)
	}
}
