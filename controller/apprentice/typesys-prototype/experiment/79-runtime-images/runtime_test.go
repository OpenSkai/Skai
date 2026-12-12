package images_test

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"skyra/typesys-prototype/act"
	boot "skyra/typesys-prototype/experiment/77-act-bootloader"
	think "skyra/typesys-prototype/experiment/78-think"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	"skyra/typesys-prototype/experiment/node"
)

func sample() node.Node {
	return node.Node{Goal: "List files", Directory: "/example", Executables: []string{"ls", "cat"}}
}
func machine(t *testing.T, image images.Image) *images.Runtime {
	t.Helper()
	r, err := images.Boot(sample(), image)
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func exec(e node.Exec) node.Observation {
	if e.Argv[0] == "ls" {
		return node.Observation{Stdout: "one file\n"}
	}
	return node.Observation{Stdout: "contents\n"}
}

func TestActMatches77(t *testing.T) {
	old := boot.Boot(sample())
	r := machine(t, images.Act())
	if r.System() != old.Prompt() {
		t.Fatal("different Act prompt")
	}
	for _, source := range []string{
		`files=tools.ls(tools.ls.flags.a)
r=tools.cat(files.stdout[0])
done(r.stdout,received.goal,r.stdout)`,
		`tools.cat(files.stdout[0])`, // should be unbound after fresh()
		`give_up()`,
		`tools.ls()`,
	} {
		want := old.Run(source, exec)
		got, err := r.Run(source, images.Driver{Exec: exec})
		if err != nil || !reflect.DeepEqual(want.End, got.End) || !reflect.DeepEqual(r.Snapshot(), want.Frame) {
			t.Fatalf("%s: %v, got %+v, want %+v", source, err, got.End, want.End)
		}
	}
}

func TestThinkMatches78(t *testing.T) {
	old, err := think.Boot(sample())
	if err != nil {
		t.Fatal(err)
	}
	r := machine(t, images.Think())
	if r.System() != old.System() {
		t.Fatal("different Think prompt")
	}
	replies := []string{
		"malformed",
		`{"program":"files=tools.ls()\nnotify(\"reading\",\"checking\",files)"}`,
		`{"message":"listed"}`,
		`{"program":"tools.cat(files.stdout[0])"}`,
		`{"message":"read"}`,
	}
	var a, b []string
	driver := func(events *[]string) images.Driver {
		i := 0
		return images.Driver{
			Ask: func(system, delta string) (string, error) {
				*events = append(*events, system, delta)
				if i >= len(replies) {
					t.Fatal("extra ask")
				}
				i++
				return replies[i-1], nil
			},
			Exec: func(e node.Exec) node.Observation {
				*events = append(*events, strings.Join(e.Argv, " "))
				return exec(e)
			},
			Notify: func(s act.Status) { *events = append(*events, s.Ref, s.Text) },
		}
	}
	d1, d2 := driver(&a), driver(&b)
	trace := r.NewTrace()
	for _, input := range []string{"list", "read it"} {
		want, err := old.TurnWithStatus(input, d1.Ask, d1.Exec, &act.Notifications{Emit: d1.Notify})
		if err != nil {
			t.Fatal(err)
		}
		got, err := trace.Record(r, input, d2)
		if err != nil || got.Message != want || !reflect.DeepEqual(a, b) {
			t.Fatalf("different events: %v\n%q\n%q", err, a, b)
		}
	}
	if !strings.Contains(strings.Join(b, "\n"), "cat one file") {
		t.Fatal("missing second call")
	}
	data, err := json.Marshal(trace)
	if err != nil {
		t.Fatal(err)
	}
	var saved images.Trace
	if err = json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	restored, err := saved.Replay(images.Think())
	if err != nil || !reflect.DeepEqual(r.Snapshot(), restored.Snapshot()) {
		t.Fatal("replay", err)
	}
	// Saved variable still works after replay, with a new driver.
	asked := false
	_, err = restored.Run("again", images.Driver{
		Exec: exec, Ask: func(_, delta string) (string, error) {
			if !asked {
				asked = true
				return `{"program":"tools.cat(files.stdout[0])"}`, nil
			}
			if !strings.Contains(delta, "contents") {
				t.Fatal(delta)
			}
			return `{"message":"ok"}`, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	saved.Turns[0].Calls[0].Request.Argv[0] = "cat"
	if _, err = saved.Replay(images.Think()); err == nil {
		t.Fatal("accepted mismatched call")
	}
}

func TestIsolation(t *testing.T) {
	r := machine(t, images.Act())
	for _, source := range []string{`ask("x")`, `remember("x")`, `evaluate("x")`, `fresh()`, `state()`, `tools.grep(received.goal)`, `load("x","y")`} {
		got, err := r.Run(source, images.Driver{Exec: func(node.Exec) node.Observation { t.Fatal("unexpected call"); return node.Observation{} }})
		if err != nil || got.End.Kind != "refused" {
			t.Fatal(source, err, got.End)
		}
	}
	for _, source := range []string{`system=ask("x")`, `system="missing main"`, `system=tools.ls()`, `load("x","y")`} {
		if _, err := images.Boot(sample(), images.Image{Name: "invalid", Source: source}); err == nil {
			t.Fatal(source)
		}
	}
	if _, err := images.Boot(node.Node{Executables: []string{"bash"}}, images.Think()); err == nil {
		t.Fatal("accepted unknown executable")
	}
}

func TestThirdImageAndIdentity(t *testing.T) {
	image := images.Image{Name: "inspect", Source: `
system = "offline"
def main(input):
    remember(input)
    evaluate("listing = tools.ls()")
    return state()
`}
	r := machine(t, image)
	trace := r.NewTrace()
	got, err := trace.Record(r, "inspect", images.Driver{Exec: exec})
	if err != nil || !strings.Contains(got.Message, "variables=[listing]") {
		t.Fatal(err, got)
	}
	if _, err := trace.Replay(image); err != nil {
		t.Fatal(err)
	}
	image.Source += "\n"
	if _, err := trace.Replay(image); err == nil {
		t.Fatal("accepted changed image")
	}
}

func TestInterruptedTurn(t *testing.T) {
	r := machine(t, images.Think())
	trace := r.NewTrace()
	_, err := trace.Record(r, "hello", images.Driver{Ask: func(string, string) (string, error) { return "", errors.New("offline") }})
	if err == nil || len(trace.Turns) != 0 {
		t.Fatal("committed interrupted turn")
	}
	if _, err := r.Run("again", images.Driver{}); err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatal(err)
	}
}

func TestAskBound(t *testing.T) {
	asks, calls := 0, 0
	_, err := machine(t, images.Think()).Run("list", images.Driver{
		Ask:  func(string, string) (string, error) { asks++; return `{"program":"tools.ls()"}`, nil },
		Exec: func(e node.Exec) node.Observation { calls++; return exec(e) },
	})
	if err == nil || asks != 16 || calls != 15 {
		t.Fatal(err, asks, calls)
	}
}
