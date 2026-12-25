package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestS01StrokeSurvives(t *testing.T) {
	w := start(t, "s01-stroke-survives")
	mark := stroke(0.1, 0.30000000000000004, 1e21, 5e-324, -1.7976931348623157e308, 1e-7, 123456789.125, 0)
	r := w.does("landed", "human", mark)
	same(t, "act", r.Act, 4) // after the boot, the session and the view
	before := w.look("human")
	same(t, "place", before.pairs(), [][2]string{{"#4", nameOf(mark)}})
	w.restart()
	after := w.look("human")
	same(t, "after a restart", after.shows(), before.shows())
	same(t, "numbers", after.Handles[after.at("#4")].Value, any(mark))
	w.stop()
	w.verifies()
}

func TestS02SameStrokeTwice(t *testing.T) {
	w := start(t, "s02-same-stroke-twice")
	from := w.look("human")
	a := w.act("human", from, stroke(1, 2, 3, 4))
	b := w.act("human", from, stroke(1, 2, 3, 4))
	v := w.look("human")
	same(t, "places", v.names(), []string{at(a.Act), at(b.Act)})
	same(t, "one handle", v.at(at(a.Act)), v.at(at(b.Act)))
	w.stop()
	l := logOf(t, w.data())
	var steps []Crossing
	for _, c := range l.crossings {
		if kind(l.handles[c.F]) == "core" {
			steps = append(steps, c)
		}
	}
	same(t, "steps", len(steps), 2)
	same(t, "f, x and z", []string{steps[0].F, steps[0].X, steps[0].Z}, []string{steps[1].F, steps[1].X, steps[1].Z})
	if steps[0].N == steps[1].N {
		t.Fatal("one occurrence")
	}
	var out strings.Builder
	w.must(index(w.path, &out))
	want := fmt.Sprintf(`{"f":"%s","observed":[{"n":%d,"z":"%s"},{"n":%d,"z":"%s"}],"x":"%s"}`,
		steps[0].F, steps[0].N, steps[0].Z, steps[1].N, steps[1].Z, steps[0].X)
	if !strings.Contains(out.String(), want) {
		t.Fatalf("index does not say %s:\n%s", want, out.String())
	}
	w.verifies()
}

func TestS03HumanAndAIDrawTheSame(t *testing.T) {
	w := start(t, "s03-human-and-ai-draw-the-same")
	a := w.does("landed", "human", stroke(1, 2, 3, 4))
	b := w.does("landed", "ai", stroke(1, 2, 3, 4))
	v := w.look("human")
	same(t, "one handle", v.at(at(a.Act)), v.at(at(b.Act)))
	w.stop()
	l := logOf(t, w.data())
	same(t, "who", []string{l.by(a.Act), l.by(b.Act)}, []string{"human", "ai"})
}

func TestS04BothErase(t *testing.T) {
	w := start(t, "s04-both-erase")
	a := w.does("landed", "human", stroke(1, 2, 3, 4))
	h, ai := w.look("human"), w.look("ai")
	same(t, "the state", h.State, ai.State)
	mark := h.at(at(a.Act))
	first := w.act("human", h, erase(at(a.Act)), mark)
	same(t, "first", first.Done, map[string]any{"erased": []any{at(a.Act)}})
	second := w.act("ai", ai, erase(at(a.Act)), mark)
	why, lost := second.Done["lost"].(string)
	if !lost || second.State == "" {
		t.Fatalf("%+v", second)
	}
	for range 2 {
		v := w.look("ai")
		place := fmt.Sprintf("lost/#%d", second.Act)
		same(t, "places", v.names(), []string{place})
		got := v.Handles[v.at(place)]
		same(t, "lost", got.Value, any(object{"lost": why, "by": "ai"}))
		same(t, "its parts", got.Parts, []string{nameOf(erase(at(a.Act)), mark)})
		w.restart()
	}
	// Only the AI can take it away.
	r := w.act("human", w.look("human"), undo(second.Act))
	if r.Done["refused"] == nil {
		t.Fatalf("%+v", r)
	}
	w.does("undone", "ai", undo(second.Act))
	same(t, "places", w.look("ai").names(), []string{})
	w.stop()
	w.verifies()
}

func TestS05FiftyStrokesLater(t *testing.T) {
	w := start(t, "s05-fifty-strokes-later")
	a := w.does("landed", "human", stroke(1, 2, 3, 4))
	ai := w.look("ai")
	from := w.look("human")
	for i := range 50 {
		w.act("human", from, stroke(0, 0, 1, float64(i)))
	}
	r := w.act("ai", ai, erase(at(a.Act)), ai.at(at(a.Act)))
	if r.Done["erased"] == nil {
		t.Fatalf("%+v", r)
	}
	same(t, "what it saw", w.lookAt("ai", "canvas", ai.State).shows(), ai.shows())
	same(t, "strokes", len(w.look("ai").Places), 50)
	w.stop()
	w.verifies()
}

func TestS06LettersAndWords(t *testing.T) {
	w := start(t, "s06-letters-and-words")
	var acts []string
	var places, marks []string
	draw := func(by string, i float64) {
		r := w.does("landed", by, stroke(0, 0, 1, i))
		places = append(places, at(r.Act))
		marks = append(marks, w.look(by).at(at(r.Act)))
		acts = append(acts, at(r.Act))
	}
	draw("human", 1)
	draw("ai", 2)
	draw("human", 3)
	h := w.does("landed", "human", object{"combine": places, "as": object{"letter": "h"}}, marks...)
	v := w.look("human")
	same(t, "places", v.names(), []string{at(h.Act)})
	letter := v.Handles[v.at(at(h.Act))]
	same(t, "letter", letter.Value, any(object{"as": object{"letter": "h"}, "of": toAny(places)}))
	same(t, "its parts", letter.Parts, marks)
	draw("ai", 4)
	v = w.look("human")
	last := places[3]
	word := w.does("landed", "ai", object{"combine": []string{at(h.Act), last}, "as": object{"word": "hi"}}, v.at(at(h.Act)), v.at(last))
	v = w.look("human")
	w.stop()

	// From the word to every act and what it was made from, with the log alone.
	l := logOf(t, w.data())
	found := map[string]bool{}
	var walk func(name string)
	walk = func(name string) {
		h := l.handles[name]
		of, ok := names(h.field("of"))
		if !ok {
			return
		}
		for i, part := range h.Parts {
			var n int
			fmt.Sscanf(of[i], "#%d", &n)
			_, found[of[i]] = l.sceneOf(n)
			walk(part)
		}
	}
	_, found[at(word.Act)] = l.sceneOf(word.Act)
	walk(v.at(at(word.Act)))
	for _, a := range append(acts, at(h.Act), at(word.Act)) {
		if !found[a] {
			t.Fatalf("no scene for %s", a)
		}
	}
	same(t, "all of them", len(found), 6)
	w.verifies()
}

func toAny(s []string) []any { return texts(s) }

func TestS07UndoAndUndoTheUndos(t *testing.T) {
	w := start(t, "s07-undo-and-undo-the-undos")
	a := w.does("landed", "human", stroke(1, 1, 2, 2))
	b := w.does("landed", "human", stroke(3, 3, 4, 4))
	before := w.look("human")
	ub := w.does("undone", "human", undo(b.Act))
	ua := w.does("undone", "human", undo(a.Act))
	same(t, "nothing", w.look("human").names(), []string{})
	for _, r := range []result{a, b, ua, ub} {
		if r := w.act("ai", w.look("ai"), undo(r.Act)); r.Done["refused"] == nil || r.State != "" {
			t.Fatalf("%+v", r)
		}
	}
	x := w.does("undone", "human", undo(ub.Act))
	y := w.does("undone", "human", undo(ua.Act))
	after := w.look("human")
	same(t, "everything", after.Places, before.Places) // and their ranks
	mine := []int{a.Act, b.Act, ub.Act, ua.Act, x.Act, y.Act}
	same(t, "mine", after.Mine, mine)
	w.restart()
	same(t, "mine after a restart", w.look("human").Mine, mine)
	same(t, "the AI's", w.look("ai").Mine, []int{})
	w.does("undone", "human", undo(b.Act)) // it is again as b left it
	w.stop()
	w.verifies()
}

func TestS08ErasedAndUndone(t *testing.T) {
	w := start(t, "s08-erased-and-undone")
	a := w.does("landed", "human", stroke(1, 1, 2, 2))
	ai := w.look("ai")
	mark := ai.at(at(a.Act))
	e := w.does("erased", "human", erase(at(a.Act)), mark)
	w.does("undone", "human", undo(e.Act))
	r := w.act("ai", ai, erase(at(a.Act)), mark)
	if r.Done["erased"] == nil {
		t.Fatalf("%+v", r)
	}
}

func TestS09ErasedAndDrawnAgain(t *testing.T) {
	w := start(t, "s09-erased-and-drawn-again")
	a := w.does("landed", "human", stroke(1, 1, 2, 2))
	ai := w.look("ai")
	mark := ai.at(at(a.Act))
	w.does("erased", "human", erase(at(a.Act)), mark)
	w.does("landed", "human", stroke(1, 1, 2, 2))
	r := w.act("ai", ai, erase(at(a.Act)), mark)
	if r.Done["lost"] == nil {
		t.Fatalf("%+v", r)
	}
}

func TestS23WhatWasNotSeen(t *testing.T) {
	w := start(t, "s23-what-was-not-seen")
	a := w.does("landed", "human", stroke(1, 1, 2, 2))
	from := w.look("human")
	b := w.does("landed", "ai", stroke(5, 5, 6, 6))
	markA, markB := nameOf(stroke(1, 1, 2, 2)), nameOf(stroke(5, 5, 6, 6))
	for _, r := range []result{
		w.act("human", from, erase(at(b.Act)), markB),
		w.act("human", from, object{"combine": []string{at(a.Act), at(b.Act)}, "as": nil}, markA, markB),
	} {
		if r.Done["refused"] == nil || r.State != "" {
			t.Fatalf("%+v", r)
		}
	}
	if r := w.act("human", from, erase(at(a.Act)), markA); r.Done["erased"] == nil {
		t.Fatalf("%+v", r)
	}
	w.stop()
	w.verifies()
}

func TestS35AMarkWithNull(t *testing.T) {
	w := start(t, "s35-a-mark-with-null")
	r := w.act("human", w.look("human"), object{"points": list{list{nil, 1.0}, list{2.0, 3.0}}, "color": "#000000", "size": 1.0})
	if r.Done["refused"] == nil || r.State != "" {
		t.Fatalf("%+v", r)
	}
	w.stop()
	l := logOf(t, w.data())
	step := l.at(r.Act + 1)
	same(t, "who refused it", kind(l.handles[step.F]), "core")
	w.verifies()
}

func TestS37AnotherCoresView(t *testing.T) {
	w := start(t, "s37-another-cores-view")
	w.fails(with(act("human", w.lookAt("human", "outbox", nil), stroke(1, 1, 2, 2)), object{"core": "canvas"}), "not a view of canvas")
	w.fails(with(act("human", w.look("human"), stroke(1, 1, 2, 2)), object{"core": "outbox"}), "not a view of outbox")
}

const counter = `
def run(input):
    memory, f, x, z = input["parts"]
    if memory["value"] == None:
        return {"value": {"ask": "read"}, "parts": [{"value": 1, "parts": []}, {"value": {"read": ["n"]}, "parts": []}]}
    index, act = z["value"]["n"]
    n = 0 if index == None else act
    return {"value": {"done": {"was": n}, "put": {"n": 0}}, "parts": [{"value": {"after": n}, "parts": []}]}
`

func TestS10DroppedInCore(t *testing.T) {
	w := start(t, "s10-dropped-in-core", "-cores", folder(t, map[string]string{"counter.star": counter, "notes.txt": "no"}))
	w.does("landed", "human", stroke(1, 1, 2, 2))
	canvas := w.look("human")
	v := w.lookAt("human", "counter", nil)
	same(t, "its own state", v.names(), []string{})
	old := act("human", v, "go")
	answered := w.do(old)
	r := into[result](t, answered)
	r2 := into[result](t, w.do(act("human", w.lookAt("human", "counter", nil), "go")))
	same(t, "it read what it put", r2.Done, map[string]any{"was": float64(r.Act)})
	same(t, "one place", w.lookAt("human", "counter", nil).names(), []string{"n"})
	same(t, "the canvas", w.look("human").shows(), canvas.shows())
	w.fails(object{"op": "look", "session": w.session("human"), "core": "canvas", "state": r2.State}, "not a state of canvas")

	// Another source under the name has the places the name has.
	w.stop()
	w.flags = []string{"-cores", folder(t, map[string]string{"counter.star": counter + "\n# another"})}
	w.start()
	same(t, "it kept its place", w.lookAt("human", "counter", nil).names(), []string{"n"})
	w.stop()
	// Without the core its past can be seen, and a retry answered.
	w.flags = nil
	w.start()
	v = w.lookAt("human", "counter", nil)
	w.fails(act("human", v, "go"), "no core")
	same(t, "a retry", w.do(old), answered)
	w.stop()
	w.verifies()
}

// runs gives a grant for a command that notes each time it runs, waits for gate if there is one, and answers.
func runs(t testing.TB, actor, gate string) (flags []string, count func() int) {
	dir := t.TempDir()
	ran := filepath.Join(dir, "ran")
	script := `cat > ` + ran + `.in; echo x >> ` + ran + `; `
	if gate != "" {
		script += `while [ ! -e ` + gate + ` ]; do sleep 0.01; done; `
	}
	script += `echo '{"ok": 1.50}'; echo oops >&2; exit 3`
	return []string{"-grants", grantsFile(t, append(editors(), object{"actor": actor, "name": "post", "command": []string{"/bin/sh", "-c", script}},
			edits("ai", "slow"), edits("human", "slow"))...)},
		func() int {
			b, _ := os.ReadFile(ran)
			return strings.Count(string(b), "x")
		}
}

func (w *world) outbox(by string, value any) object {
	w.t.Helper()
	return act(by, w.lookAt(by, "outbox", nil), value)
}

func TestS12CommandRunsOnce(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "gate")
	flags, count := runs(t, "human", gate)
	w := start(t, "s12-command-runs-once", flags...)
	q := w.outbox("human", object{"send": object{"b": 1.0, "a": "x"}, "to": "post"})
	id := w.ask(q)
	for count() == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	open := w.stats()["open"].([]any)
	during := w.do(q)
	same(t, "during", during, object{"id": id, "act": during["act"], "unresolved": open[0]})
	w.must(os.WriteFile(gate, nil, 0o644))
	final := w.wait(id)
	want := object{"id": id, "act": during["act"], "done": object{"sent": "*"}, "state": final["state"]}
	same(t, "in the end", final, want)
	same(t, "a retry after", w.do(q), final)
	w.restart()
	w.session("human")
	same(t, "a retry after a restart", w.do(q), final)
	same(t, "runs", count(), 1)
	v := w.lookAt("human", "outbox", nil)
	same(t, "what came back", v.Handles[v.Places[0].handle].Value, any(object{
		"sent": object{"a": "x", "b": 1.0}, "answer": object{"exit": 3.0, "output": object{"ok": 1.5}, "stderr": "oops\n"}}))
	w.stop()
	w.verifies()
}

func TestS12InterruptedCommand(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "gate")
	flags, count := runs(t, "human", gate)
	w := start(t, "s12-interrupted-command", flags...)
	q := w.outbox("human", object{"send": 1.0, "to": "post"})
	w.ask(q)
	for count() == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	w.cmd.Process.Kill()
	w.ends()
	w.must(os.WriteFile(gate, nil, 0o644)) // let the orphan end
	w.start()
	w.session("human")
	a := w.do(q)
	if a["unresolved"] == nil {
		t.Fatal(a)
	}
	same(t, "open", w.stats()["open"], any([]any{a["unresolved"]}))
	delete(q, "id")
	if a := w.do(q); a["done"] == nil {
		t.Fatal(a)
	}
	same(t, "runs", count(), 2)
	same(t, "only the second was put", len(w.lookAt("human", "outbox", nil).Places), 1)
	w.stop()
	same(t, "open", len(w.verifies().Open), 1)
}

func TestS14NotGranted(t *testing.T) {
	flags, count := runs(t, "human", "")
	w := start(t, "s14-not-granted", flags...)
	q := w.outbox("ai", object{"send": 1.0, "to": "post"})
	r := into[result](t, w.do(q))
	if r.Done["refused"] == nil || r.State != "" {
		t.Fatalf("%+v", r)
	}
	same(t, "runs", count(), 0)
	w.stop()
	w.verifies()
}

func TestS15SlowCommandHoldsNobodyUp(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "gate")
	flags, _ := runs(t, "human", gate)
	w := start(t, "s15-slow-command", flags...)
	id := w.ask(w.outbox("human", object{"send": 1.0, "to": "post"}))
	w.does("landed", "ai", stroke(1, 1, 2, 2))
	id2 := w.ask(w.outbox("human", object{"send": 2.0, "to": "post"}))
	w.does("landed", "human", stroke(1, 1, 2, 3))
	same(t, "open", len(w.stats()["open"].([]any)), 2)
	w.must(os.WriteFile(gate, nil, 0o644))
	// Closing waits for both.
	w.stdin.Close()
	for _, id := range []string{id, id2} {
		if a := w.wait(id); a == nil || a["state"] == nil {
			t.Fatal(a)
		}
	}
	w.stop()
	same(t, "open", len(w.verifies().Open), 0)
}

func TestS16StrokeSavesTheSame(t *testing.T) {
	for _, follow := range []bool{false, true} {
		w := newWorld(t, fmt.Sprintf("s16-stroke-saves-the-same-follow-%v", follow))
		w.fail = "nosync:"
		w.start()
		w.quiet = true // the numbers are what matters
		v := w.looks(object{"session": w.session("human"), "core": "canvas", "follow": follow})
		sizes := map[int]float64{}
		for i := 1; i <= 2001; i++ {
			points := []float64{}
			for p := range 60 {
				points = append(points, 100+float64(p)*1.25, 200.5+float64(i%7))
			}
			points[0] += float64(i) / 1024
			measured := i == 11 || i == 2001
			if measured && !follow {
				v = w.look("human")
			}
			before := w.stats()
			w.act("human", v, stroke(points...))
			if follow {
				v = w.shown() // the next act says that it was installed
			}
			if measured {
				after := w.stats()
				sizes[i] = after["bytes"].(float64) - before["bytes"].(float64)
				same(t, "syncs", after["syncs"].(float64)-before["syncs"].(float64), 1.0)
				same(t, "entries", after["entries"].(float64)-before["entries"].(float64), 1.0)
			}
		}
		w.quiet = false
		w.wrote("bytes saved by stroke 11 and 2001", object{"a page follows": follow}, object{"11": sizes[11], "2001": sizes[2001]})
		if grew := sizes[2001] / sizes[11]; grew > 1.1 || grew < 0.9 {
			t.Fatalf("%v", sizes)
		}
	}
}

func TestS19UndoTheSameEraseTwice(t *testing.T) {
	w := start(t, "s19-undo-the-same-erase-twice")
	a := w.does("landed", "human", stroke(1, 1, 2, 2))
	mark := w.look("ai").at(at(a.Act))
	e := w.does("erased", "ai", erase(at(a.Act)), mark)
	w.does("undone", "ai", undo(e.Act))
	w.does("erased", "human", erase(at(a.Act)), mark)
	r := w.does("lost", "ai", undo(e.Act))
	v := w.look("ai")
	same(t, "places", v.names(), []string{fmt.Sprintf("lost/#%d", r.Act)})
	same(t, "nothing is there now", v.Handles[v.Places[0].handle].Parts, []string{nameOf(undo(e.Act))})
	w.stop()
	w.verifies()
}

const slowPut = `
def run(input):
    memory, f, x, z = input["parts"]
    def new(value): return {"value": value, "parts": []}
    ask = lambda name, m, r: {"value": {"ask": name}, "parts": [new(m), new(r)]}
    if memory["value"] == None:
        if z["value"] == "put":
            return {"value": {"done": {}, "put": {"p": 0}}, "parts": [new("somebody else's")]}
        return ask("read", [1, z["value"]], {"read": ["p"]})
    stage, how = memory["value"]
    if stage == 1:
        return ask("post", [2, how], "go")
    if stage == 2 and how == "again":
        return ask("read", [3, how], {"read": ["p"]})
    return {"value": {"done": {}, "put": {"p": 0}}, "parts": [new("slow")]}
`

func TestS20PutAfterACommand(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "gate")
	flags, _ := runs(t, "ai", gate)
	w := start(t, "s20-put-after-a-command", append(flags, "-cores", folder(t, map[string]string{"slow.star": slowPut}))...)
	from := w.lookAt("ai", "slow", nil)
	theirs := w.lookAt("human", "slow", nil)
	lands := w.ask(act("ai", from, "again"))
	fails := w.ask(act("ai", from, "once"))
	into[result](t, w.do(act("human", theirs, "put")))
	w.must(os.WriteFile(gate, nil, 0o644))
	// Either command may end first, so the second to end may meet the first's put too.
	r := into[result](t, w.wait(fails))
	if !strings.Contains(r.Failed, "changed since it was read") {
		t.Fatalf("%+v", r)
	}
	if r := into[result](t, w.wait(lands)); r.State == "" {
		t.Fatalf("%+v", r)
	}
	w.stop()
	w.verifies()
}

// Found by the independent checks: an ask for "" ended the action without a word.
func TestAskingForANamelessFunction(t *testing.T) {
	const core = `
def run(input):
    if "actor" in input["parts"][1]["value"]:
        n = {"value": None, "parts": []}
        return {"value": {"ask": ""}, "parts": [n, n]}
    return {"value": {"done": input["parts"][3]["value"]}, "parts": []}
`
	w := start(t, "ask-for-a-nameless-function", "-cores", folder(t, map[string]string{"nameless.star": core}))
	answer := w.do(act("ai", w.lookAt("ai", "nameless", nil), nil))
	if done, _ := answer["done"].(object); done["denied"] == nil {
		t.Fatalf("%v", answer)
	}
	w.stop()
	w.verifies()
}

func TestS36PutsWhatNeverWas(t *testing.T) {
	w := start(t, "s36", "-cores", folder(t, map[string]string{
		"c.star": body(`return new({"done": 1, "put": z["value"]}, [new("x"), new("y")])`)}))
	puts := func(put object) object { return w.do(act("ai", w.lookAt("ai", "c", nil), put)) }
	first := puts(object{"p": 0.0})
	left := first["act"]
	for _, put := range []object{
		{"p": list{0.0, 0.0}},           // nobody ever left x there before anything was done
		{"new": list{0.0, 0.0}},         // nor in a new place
		{"p": list{1.0, left}},          // that act left x and not y
		{"p": list{nil, left}},          // and not nothing
		{"new": list{0.0, left}},        // and in p, not here
		{"p": list{0.0, 1.0}},           // that was no act of this core
		{"p": 1.0, "q": list{0.0, 0.0}}, // one wrong place takes the other with it
	} {
		a := puts(put)
		if a["failed"] == nil {
			t.Fatalf("%v: %v", put, a)
		}
		l := logOf(t, w.data())
		last := l.crossings[len(l.crossings)-1]
		same(t, "the last crossing", l.handles[last.F].str("supervisor"), "put")
		if l.handles[last.Z].field("failed") == nil {
			t.Fatalf("%v: put gave %v", put, l.handles[last.Z].Value)
		}
		same(t, "the state", any(w.lookAt("ai", "c", nil).State), first["state"])
	}
	same(t, "what is true may be said", puts(object{"p": list{0.0, left}})["failed"], nil)
	w.stop()
	w.verifies()
}
