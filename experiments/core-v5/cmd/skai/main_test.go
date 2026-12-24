package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestHostInterface(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	c := p.start("")
	early := stroke(1)
	for _, q := range []request{
		early,
		ask("nonsense", nil),
		mount("p", "pencils"), // unbound
		mount("../p", "counter"),
		mount("p", "missing"),
		ask("mount", object{"name": "p", "program": "pencils", "with": object{"think": "p"}}),
		ask("unmount", object{"name": "p"}),
		ask("dispatch", nil),
		{ID: uuid()},
	} {
		c.want(q, "denied")
	}
	c.canvas()
	c.want(mount("k", "counter"), "mounted", "revision", 0, "copy", "ok")
	c.want(mount("p", "counter"), "denied")
	c.want(mount("P", "counter"), "denied")
	c.want(mount("p", "pencils"), "mounted")
	c.want(ask("mount", object{"name": "p", "program": "pencils", "with": object{}}), "denied")
	c.want(ask("mount", object{"name": "q", "program": "pencils", "with": object{"think": "h"}}), "denied")
	c.want(ask("mount", object{"name": "k2", "program": "counter", "with": object{"x": "h"}}), "denied")
	c.want(dispatch("p", "answered", object{}), "denied")
	c.want(dispatch("think", "ask", object{"text": "hi"}), "denied")
	c.want(count("nowhere"), "denied")

	// Nothing was recorded for the early stroke, so its retry runs.
	a := c.want(early, "committed", "revision", 1)
	if !a.Saved {
		t.Fatal("a stroke must be saved")
	}
	if e := c.changed("p/strokes", 1); e.Name != "p" || !e.Saved {
		t.Fatalf("%+v", e)
	}
	b := c.want(stroke(1), "committed", "revision", 2)
	if again := c.do(early); !reflect.DeepEqual(a, again) || a.Args.Handle == b.Args.Handle {
		t.Fatalf("%+v then %+v", a, again)
	}
	early.Args = object{}
	c.want(early, "denied")
	c.want(dispatch("p/strokes", "add", mark(3)), "ok", "revision", 3)
	c.want(stroke(0), "failed")
	c.want(count("p/strokes"), "ok", "result", 3, "revision", 3)
	c.want(view("h", "eval", object{"text": "value($4)"}, "p/strokes"), "failed")

	bad := uuid()
	c.line("nope")
	c.line(`{"id":"` + bad + `","op":"search","saved":true}`)
	check(t, c.await(bad), "denied")

	// Connection work is not remembered: the same id runs every time.
	off, on := ask("unmount", object{"name": "p"}), mount("p", "pencils")
	for range 2 {
		c.want(off, "unmounted")
		c.want(count("p/strokes"), "denied")
		c.want(dispatch("p/strokes", "add", mark(1)), "denied")
		c.want(on, "mounted")
	}
	c.want(stroke(4), "committed", "revision", 4)
	c.close()
	if got := p.copy("p").child("strokes"); got.Revision != 4 || got.Program != "strokes" || got.Changes[2]["size"] != 3.0 {
		t.Fatal(got)
	}
}

func TestSavedMeansTheAnswerIsSafe(t *testing.T) {
	t.Parallel()
	c := newProject(t).start("")
	c.want(mount("a", "counter"), "mounted")
	c.want(mount("b", "counter"), "mounted")
	add := dispatch("a", "add", object{"by": 5})
	if c.want(add, "accepted", "revision", 1, "total", 5).Saved || c.changed("a", 1).Saved {
		t.Fatal("nothing was flushed")
	}
	if !c.want(dispatch("b", "save", nil), "flushed", "total", 0).Saved {
		t.Fatal("save must be saved")
	}
	if !c.do(add).Saved {
		t.Fatal("one flush covers every instance")
	}
	c.want(dispatch("a", "add", object{"by": 1.5}), "failed")
	c.close()
}

func TestDrawingContinuesWhileThinkWaits(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	c := p.start("", "-think-delay", "900ms")
	c.canvas()
	c.want(dispatch("p", "open", object{"conversation": "c"}), "opened")
	c.want(dispatch("p", "open", object{"conversation": "c"}), "opened")
	c.want(dispatch("p", "open", object{"conversation": "think"}), "failed")
	one := c.want(stroke(1), "committed", "revision", 1)
	began := time.Now()
	q := c.want(dispatch("p", "ask", note("q", sized("why?"))), "asked")
	c.want(stroke(2), "committed", "revision", 2)
	c.want(dispatch("p", "move", note("q", object{"x": 300, "y": 300})), "ok")
	c.want(dispatch("p", "strike", note("q", object{"mark": mark(3)})), "committed", "revision", 3)
	if took := time.Since(began); took > 800*time.Millisecond {
		t.Skipf("the machine is too busy to tell: %v", took)
	}
	if p.calls() != 1 {
		t.Fatal("think has not started")
	}
	if e := c.changed("p/c", 4); !e.Saved || len(e.Revisions) != 1 {
		t.Fatalf("%+v", e)
	}
	c.close()
	paper := p.copy("p").child("c").notes()
	answer := paper["q/answer"]
	// The question and one stroke, as they were when it was asked.
	if answer["text"] != "why? (seen 2 changes)" || answer["x"] != 300.0 || answer["y"] != 356.0 || paper["q"]["pinned"] != true {
		t.Fatalf("%v", paper)
	}
	handles := append(append([]string{}, one.Args.Definition.Dependencies...), q.Args.Definition.Dependencies...)
	refs, _ := json.Marshal(handles)
	if !bytes.Contains(p.read(), append([]byte(`"references":`), refs...)) {
		t.Fatalf("the answer does not cite %s", refs)
	}
}

// puppet does what its request says, so trees can be written as data. It
// counts its own changes in memory, to show whether that was rolled back.
const puppet = `
const end = s => {
  const { do: what, status = 'ok', flush } = s.v
  if (what === 'throw') throw Error('puppet trouble')
  if (what === 'exit') process.exit(3)
  const reply = { reply: { status, seen: s.seen, results: s.results, view: s.view }, flush }
  return { state: s, effects: what === 'never' ? [] : what === 'twice' ? [reply, reply] : [reply] }
}
module.exports = { initial: () => ({}), step(s, e) {
  if (e.kind === 'restore') return { state: { seen: e.changes.length, children: e.children }, effects: [] }
  if (e.kind === 'request') {
    const effects = (e.value && e.value.effects) || []
    s = { ...s, v: e.op === 'back' ? { effects: [] } : e.value || {}, view: e.view, results: {}, waiting: effects.filter(x => x.call).length }
    if (e.op === 'back') return { state: { ...s, waiting: 1 }, effects: [{ call: { target: 'self', op: 'persist', args: { change: e.value } }, ref: 'back' }] }
    return s.waiting ? { state: s, effects } : { state: s, effects: [...effects, ...end(s).effects] }
  }
  s = { ...s, waiting: s.waiting - 1, results: { ...s.results, [e.ref]: e.value }, seen: s.seen + (e.value.revision && !e.value.changes ? 1 : 0) }
  return s.waiting ? { state: s, effects: [] } : end(s)
} }`

func (p *project) install(name string, needs map[string]string, creates []string, core string) {
	p.t.Helper()
	if p.programs == "../../programs" {
		p.programs = p.t.TempDir()
	}
	dir := filepath.Join(p.programs, name)
	meta, _ := json.Marshal(object{"name": name, "version": 1, "operations": []string{"go"}, "internal": []string{"back"}, "needs": needs, "creates": creates})
	err := os.MkdirAll(dir, 0o755)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "program.json"), meta, 0o644)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "core.js"), []byte(core), 0o644)
	}
	if err != nil {
		p.t.Fatal(err)
	}
}

func call(ref, target, op string, args any, view ...string) object {
	v := object{"op": op, "args": args}
	if target != "" {
		v["target"] = target
	}
	if view != nil {
		v["view"] = view
	}
	return object{"call": v, "ref": ref}
}
func persist(ref string, change any) object {
	return call(ref, "self", "persist", object{"change": object{"is": change}})
}
func create(name, program string) object {
	return call("create "+name, "", "create", object{"name": name, "program": program})
}
func do(effects ...object) object { return object{"effects": effects} }
func with(o object, k string, v any) object {
	o[k] = v
	return o
}

func ending(what string, effects ...object) object {
	return with(do(effects...), "do", what)
}
func refusing(effects ...object) object {
	return with(do(effects...), "status", "failed")
}

func dig(v any, keys ...string) any {
	for _, k := range keys {
		m, _ := v.(object)
		v = m[k]
	}
	return v
}

func TestComposedTreeIsAllOrNothing(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.install("tree", nil, []string{"tree"}, puppet)
	c := p.start("")
	c.want(mount("a", "tree"), "mounted")
	c.want(mount("h", "human"), "mounted")
	run := func(v object) request { return dispatch("a", "go", v) }

	// Built in one request, three deep, several changes each.
	r := c.want(run(do(
		persist("1", 1), create("b", "tree"), persist("2", 2),
		call("b", "b", "go", do(create("c", "tree"), call("c", "c", "go", do(persist("deep", "x"))))),
		call("again", "b", "go", do(persist("late", "y"))),
		call("look", "b", "read", nil), call("me", "self", "read", nil),
	)), "ok", "seen", 2)
	if dig(r.Args.Value, "results", "2", "revision") != 2.0 || dig(r.Args.Value, "results", "look", "revision") != 1.0 || dig(r.Args.Value, "results", "me", "revision") != 2.0 {
		t.Fatalf("%v", r.Args.Value)
	}
	if e := c.changed("a/b/c", 1); fmt.Sprint(e.Revisions) != "map[a:2 a/b:1 a/b/c:1]" {
		t.Fatal(e)
	}
	total := func(want int) {
		t.Helper()
		c.want(count("a", "a/b", "a/b/c"), "ok", "result", want)
	}
	total(4)

	for _, what := range []string{"throw", "exit", "never", "twice"} {
		q := run(do(persist("1", 1), create("new", "tree"), call("n", "new", "go", do(persist("n", 1))),
			call("b", "b", "go", do(persist("b", 1), call("c", "c", "go", ending(what, persist("deep", 1)))))))
		r := c.want(q, "failed")
		if r.Saved || !strings.Contains(fmt.Sprint(r.Args.Value["error"]), "a/b: a/b/c: ") {
			t.Fatal(r)
		}
		total(4)
		c.want(count("a/new"), "denied")
	}

	// A core that replies failed loses its work and what is below it. Its
	// caller carries on, and sees the instance as it was.
	r = c.want(run(do(
		persist("1", 1),
		call("bad", "b", "go", refusing(persist("b", 1), create("d", "tree"), call("c", "c", "go", do(persist("deep", 1))))),
		call("good", "b", "go", do(call("c", "c", "go", do(persist("deep", 1))), create("d", "tree"))),
	)), "ok", "seen", 3)
	if dig(r.Args.Value, "results", "bad", "status") != "failed" || dig(r.Args.Value, "results", "good", "seen") != 1.0 ||
		dig(r.Args.Value, "results", "good", "results", "c", "seen") != 2.0 {
		t.Fatalf("%v", r.Args.Value)
	}
	total(6)
	q := run(refusing(persist("1", 1)))
	r = c.want(q, "failed")
	if again := c.do(q); !reflect.DeepEqual(again.Args, r.Args) {
		t.Fatal("a reply of failed is still the reply")
	}
	total(6)

	// Limits.
	r = c.want(run(do(
		create("b", "tree"), create("../x", "tree"), create("self", "tree"), create("k", "human"),
		call("up", "a", "go", nil), call("deep", "b/c", "go", nil), call("self", "self", "go", nil),
		call("internal", "b", "back", nil), call("op", "b", "nope", nil),
		call("view", "b", "go", nil, "a"), call("ok", "b", "go", nil, "self", "b"), call("old", "", "flush", nil),
	)), "ok")
	for ref, want := range map[string]string{
		"create b": "failed", "create ../x": "failed", "create self": "failed", "create k": "denied",
		"up": "denied", "deep": "denied", "self": "denied", "internal": "denied", "op": "denied",
		"view": "denied", "ok": "ok", "old": "denied",
	} {
		if got := dig(r.Args.Value, "results", ref, "status"); got != want {
			t.Fatalf("%s gave %v", ref, got)
		}
	}
	seen := dig(r.Args.Value, "results", "ok", "view").([]any)
	if len(seen) != 2 || dig(seen[0], "name") != "self" || dig(seen[1], "revision") != 1.0 || len(dig(seen[1], "changes").([]any)) != 1 {
		t.Fatal(seen)
	}
	c.want(run(do(persist("1", 1), object{"start": object{"target": "b", "op": "go"}, "then": "back"})), "failed")
	total(6)

	// A flush asked for below the root covers the commit. A discarded one does not.
	flushing := func(o object) object { return with(o, "flush", true) }
	if !c.want(run(do(call("b", "b", "go", flushing(do())))), "ok").Saved {
		t.Fatal("a lower flush was ignored")
	}
	if c.want(run(do(call("b", "b", "go", flushing(refusing())))), "ok").Saved {
		t.Fatal("flushed for work that was discarded")
	}
	c.close()
	c = p.start("")
	c.want(mount("a", "tree"), "mounted", "revision", 3)
	c.want(run(do(persist("1", 1))), "ok", "seen", 4)
	c.close()
	if p.copy("a").child("b").child("c").Revision != 2 {
		t.Fatal("wrong copy")
	}
}

func TestTreesThatShareInstances(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.install("leaf", nil, nil, puppet)
	p.install("pair", map[string]string{"one": "leaf", "two": "leaf"}, nil, puppet)
	c := p.start("")
	c.want(mount("x", "leaf"), "mounted")
	c.want(mount("y", "leaf"), "mounted")
	c.want(mount("h", "human"), "mounted")
	bind := func(name, one, two string) request {
		return ask("mount", object{"name": name, "program": "pair", "with": object{"one": one, "two": two}})
	}
	c.want(bind("a", "x", "y"), "mounted")
	c.want(bind("b", "y", "x"), "mounted") // reaches the same two in the other order
	c.want(bind("a", "y", "x"), "denied")
	c.want(bind("c", "a", "x"), "denied")
	const rounds = 15
	var sent []request
	for range rounds {
		for _, name := range []string{"a", "b"} {
			q := dispatch(name, "go", do(call("1", "one", "go", do(persist("1", name))), call("2", "two", "go", do(persist("2", name))), persist("me", name)))
			c.send(q)
			sent = append(sent, q)
		}
	}
	for i, q := range sent {
		r := c.await(q.ID)
		check(t, r, "ok", "seen", i/2+1)
		// Each tree had both to itself: they moved in step.
		if a, b := dig(r.Args.Value, "results", "1", "seen"), dig(r.Args.Value, "results", "2", "seen"); a != b {
			t.Fatalf("saw half of another request: %v %v", a, b)
		}
	}
	c.want(count("x", "y"), "ok", "result", rounds*4)
	c.close()
}

func TestPhysics(t *testing.T) {
	t.Parallel()
	core, _ := filepath.Abs("../../programs/notes/core.js")
	out, err := exec.Command("node", "testdata/physics.cjs", core).CombinedOutput()
	if err != nil {
		t.Fatalf("%.3000s", out)
	}
	t.Logf("%s", out)
}

func TestNewPhysicsMovesNothing(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	shipped := p.programs
	p.programs = t.TempDir()
	if err := os.CopyFS(p.programs, os.DirFS(shipped)); err != nil {
		t.Fatal(err)
	}
	c := p.start("")
	c.canvas()
	c.want(dispatch("p", "open", object{"conversation": "c"}), "opened")
	add := func(id string, x int) request {
		v := note(id, sized(id))
		v["x"] = x
		return dispatch("p", "note", v)
	}
	c.want(add("a", 0), "ok")
	c.want(add("b", 116), "ok") // exactly the gap
	c.close()
	before, _ := os.ReadFile(filepath.Join(p.dir, "p.skai.json"))

	path := filepath.Join(p.programs, "notes", "core.js")
	core, _ := os.ReadFile(path)
	changed := bytes.Replace(core, []byte("GAP = 16"), []byte("GAP = 50"), 1)
	if bytes.Equal(core, changed) {
		t.Fatal("nothing to change")
	}
	os.WriteFile(path, changed, 0o644)
	c = p.start("")
	c.want(mount("p", "pencils"), "mounted", "copy", "ok")
	c.close()
	if after, _ := os.ReadFile(filepath.Join(p.dir, "p.skai.json")); !bytes.Equal(before, after) {
		t.Fatal("reopening moved something")
	}
	c = p.start("")
	c.want(mount("p", "pencils"), "mounted")
	r := c.want(add("far", 1000), "ok")
	if fmt.Sprint(dig(r.Args.Value, "moved", "far")) != "map[x:1000 y:0]" {
		t.Fatal(r.Args.Value)
	}
	r = c.want(add("next", 1001), "ok")
	if fmt.Sprint(dig(r.Args.Value, "moved", "next")) != "map[x:1001 y:0]" || dig(r.Args.Value, "moved", "far") == nil {
		t.Fatal(r.Args.Value)
	}
	c.close()
	n := p.copy("p").child("c").notes()
	if d := n["far"]["y"].(float64); d != 90 && d != -90 {
		t.Fatalf("the new gap was not used: %v", n)
	}
}

// A result whose delivery crashes the core waits for a fixed core.
func TestDeliveryWaitsForAWorkingCore(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.install("asker", map[string]string{"model": "think"}, nil, strings.Replace(puppet, "if (e.op === 'back') return", "if (e.op === 'back') throw Error('cannot take it'); if (0) return", 1))
	c := p.start("")
	c.want(mount("think", "think"), "mounted")
	c.want(ask("mount", object{"name": "a", "program": "asker", "with": object{"model": "think"}}), "mounted")
	question := func(text string) object {
		return object{"start": object{"target": "model", "op": "ask", "args": object{"text": text}, "view": []string{"self"}}, "then": "back"}
	}
	r := c.want(dispatch("a", "go", do(call("no", "model", "ask", object{"text": "x"}), persist("1", 1), question("one"), question("two"))), "ok")
	if !r.Saved || dig(r.Args.Value, "results", "no", "status") != "denied" {
		t.Fatal(r)
	}
	c.want(dispatch("a", "go", refusing(question("never"))), "failed")
	c.close()
	if !strings.Contains(c.stderr.String(), "could not deliver") || p.calls() != 2 {
		t.Fatal(p.calls(), c.stderr.String())
	}
	c = p.start("")
	c.close()
	p.install("asker", map[string]string{"model": "think"}, nil, puppet)
	for range 2 {
		c = p.start("")
		c.close()
	}
	got := p.copy("a")
	if got.Revision != 3 || p.calls() != 2 {
		t.Fatalf("%+v after %d calls", got, p.calls())
	}
	for _, change := range got.Changes[1:] {
		if change["start"] != r.Args.Definition.Dependencies[0] || dig(change, "result", "status") != "ok" || dig(change, "result", "revisions", "self") != 1.0 {
			t.Fatal(change)
		}
	}
}

func TestSyncCost(t *testing.T) {
	t.Parallel()
	base := newProject(t)
	c := base.start("")
	c.canvas()
	c.want(mount("k", "counter"), "mounted")
	c.want(dispatch("p", "open", object{"conversation": "c"}), "opened")
	c.want(dispatch("p", "note", note("n", sized("n"))), "ok")
	c.want(stroke(1), "committed")
	c.close()
	run := func(make func(i int) request, n int) int {
		p := base.clone()
		path := filepath.Join(t.TempDir(), "stats")
		c := p.start("", "-stats", path)
		c.canvas()
		c.want(mount("k", "counter"), "mounted")
		for i := range n {
			c.do(make(i))
		}
		s := p.stats(c, path)
		if s.Flushed_bytes != len(p.read()) {
			t.Fatal(s, len(p.read()))
		}
		return s.Syncs
	}
	for _, x := range []struct {
		name string
		make func(i int) request
		want int
	}{
		{"counter add", func(int) request { return dispatch("k", "add", object{"by": 1}) }, 0},
		{"counter save", func(int) request { return dispatch("k", "save", nil) }, 1},
		{"human eval", func(int) request { return count("p/c") }, 0},
		{"stroke", func(int) request { return stroke(1) }, 1},
		{"open", func(i int) request { return dispatch("p", "open", object{"conversation": fmt.Sprint("o", i)}) }, 1},
		{"note", func(i int) request { return dispatch("p", "note", note(fmt.Sprint("m", i), sized("m"))) }, 1},
		{"move", func(i int) request { return dispatch("p", "move", note("n", object{"x": i * 7, "y": 0})) }, 1},
		{"strike", func(int) request { return dispatch("p", "strike", note("n", object{"mark": mark(2)})) }, 1},
		{"ask, result and answer", func(i int) request { return dispatch("p", "ask", note(fmt.Sprint("q", i), sized("?"))) }, 3},
	} {
		// The first request can stand in for the flush at close.
		got := (run(x.make, 9) - run(x.make, 1)) / 8
		t.Logf("%s: %d", x.name, got)
		if got != x.want {
			t.Errorf("%s: %d syncs, want %d", x.name, got, x.want)
		}
	}
}

// Each lane kills a copy of the same prepared project at every step of a
// session, kills the reopening too, then checks the third.
func TestKillAtEveryStep(t *testing.T) {
	base := newProject(t)
	c := base.start("")
	c.canvas()
	c.want(dispatch("p", "open", object{"conversation": "c"}), "opened")
	c.want(dispatch("p", "note", note("n", sized("n"))), "ok")
	c.want(stroke(1), "committed")
	c.close()

	type outcome struct{ strokes, notes, children int }
	of := func(p project) outcome {
		c := p.copy("p")
		return outcome{c.child("strokes").Revision, c.child("c").Revision, len(c.Children)}
	}
	was := of(base)
	for _, x := range []struct {
		name string
		make func() request
		done outcome
	}{
		{"strike", func() request { return dispatch("p", "strike", note("n", object{"mark": mark(7)})) },
			outcome{was.strokes + 1, was.notes + 1, was.children}},
		{"open", func() request { return dispatch("p", "open", object{"conversation": "d"}) },
			outcome{was.strokes, was.notes, was.children + 1}},
		{"ask", func() request { return dispatch("p", "ask", note("q", sized("why?"))) },
			outcome{was.strokes, was.notes + 2, was.children}},
	} {
		for _, flags := range [][]string{nil, {"-lose-unflushed"}} {
			t.Run(x.name+strings.Join(flags, ""), func(t *testing.T) {
				t.Parallel()
				interrupted := 0
				for n := 1; ; n++ {
					if n > 500 {
						t.Fatal("the run never finishes")
					}
					here := base
					here.t = t
					p, q := here.clone(), x.make()
					crash := func(at int) []string { return append([]string{"-crash-at", strconv.Itoa(at)}, flags...) }
					var promised *reply
					keep := func(r *reply) {
						if r == nil {
							return
						}
						if promised != nil && !reflect.DeepEqual(promised, r) {
							t.Fatalf("step %d: promised %+v, then %+v", n, promised, r)
						}
						if r.Saved {
							promised = r
						}
					}
					session := func(at int) bool {
						c := p.start("", crash(at)...)
						if c.try(mount("p", "pencils")) != nil {
							keep(c.try(q))
						}
						// Closing waits for an answer still on its way.
						return c.killed()
					}
					finished := !session(n)
					if !finished {
						session(1 + n*7%45)
					}

					// Whole or absent, before anything is retried.
					c := p.start("")
					c.want(mount("p", "pencils"), "mounted", "copy", "ok")
					if x.name == "strike" {
						c.want(mount("h", "human"), "mounted")
						got := c.do(count("p/strokes", "p/c")).Args.Value["result"].(float64)
						if got != float64(was.strokes+was.notes) && got != float64(was.strokes+was.notes+2) {
							t.Fatalf("step %d: half a request: %v", n, got)
						}
					}
					r := c.do(q)
					if keep(r); !r.Saved || r.status() == "failed" {
						t.Fatalf("step %d: %+v", n, r)
					}
					c.close()
					if got := of(p); got != x.done {
						t.Fatalf("step %d: %+v, want %+v", n, got, x.done)
					}
					if x.name == "ask" {
						text := p.copy("p").child("c").notes()["q/answer"]["text"]
						if text == "No answer: interrupted" {
							interrupted++
						} else if text != "why? (seen 3 changes)" || p.calls() != 1 {
							t.Fatalf("step %d: %q after %d calls", n, text, p.calls())
						}
						if p.calls() > 1 {
							t.Fatalf("step %d: %d calls", n, p.calls())
						}
					}
					if finished {
						t.Logf("%d steps, %d interrupted", n-1, interrupted)
						return
					}
				}
			})
		}
	}
}

func TestWriteAndSyncFailures(t *testing.T) {
	t.Parallel()
	for _, op := range []string{"write", "sync"} {
		for n := 0; ; n++ {
			p := newProject(t)
			c := p.start(fmt.Sprintf("%s:%d", op, n))
			script := []request{
				mount("think", "think"),
				ask("mount", object{"name": "p", "program": "pencils", "with": object{"think": "think"}}),
				stroke(1), stroke(2),
			}
			promised := map[string]*reply{}
			for _, q := range script {
				r := c.try(q)
				if r == nil {
					break
				}
				if r.Saved && q.Op == "dispatch" {
					promised[q.ID] = r
				}
			}
			c.in.Close()
			for r := c.next(); r != nil; r = c.next() {
				if r.Op != "changed" {
					t.Fatalf("%s %d: replied after stopping: %+v", op, n, r)
				}
			}
			if c.cmd.Wait() == nil {
				if n < 3 {
					t.Fatalf("only %d %ss", n, op)
				}
				break
			}
			if !strings.Contains(c.stderr.String(), "injected") {
				t.Fatal(c.stderr.String())
			}
			c = p.start("")
			c.want(script[0], "mounted")
			c.want(script[1], "mounted")
			for i, q := range script[2:] {
				r := c.want(q, "committed", "revision", i+1)
				if old := promised[q.ID]; old != nil && !reflect.DeepEqual(old, r) {
					t.Fatalf("%s %d: saved %+v, now %+v", op, n, old, r)
				}
			}
			c.close()
			if p.copy("p").child("strokes").Revision != 2 {
				t.Fatal("wrong copy")
			}
		}
	}
}

func TestJournalDamage(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	c := p.start("")
	add := func(by int) request { return dispatch("k", "add", object{"by": by}) }
	c.want(mount("k", "counter"), "mounted")
	c.want(add(1), "accepted")
	c.want(dispatch("k", "save", nil), "flushed")
	c.want(add(2), "accepted")
	c.want(add(3), "accepted")
	c.cmd.Process.Kill()
	c.killed()
	good := p.read()
	marker := bytes.LastIndex(good, []byte(`"kind":"flush"`))
	end := marker + bytes.IndexByte(good[marker:], '\n') + 1
	if marker < 0 || end >= len(good) {
		t.Fatal("no unflushed tail")
	}
	flip := func(at int) []byte {
		b := bytes.Clone(good)
		b[at] ^= 1
		return b
	}
	for _, damaged := range [][]byte{
		flip(end), flip(end + 70), good[:end], good[:end+1], good[:end+100],
		append(bytes.Clone(good[:end]), "garbage\n\x00"...),
	} {
		os.RemoveAll(p.dir)
		os.WriteFile(p.journal, damaged, 0o600)
		c := p.start("")
		c.want(mount("k", "counter"), "mounted", "revision", 1)
		c.want(add(9), "accepted", "revision", 2, "total", 10)
		c.close()
		c = p.start("") // what was kept is sound
		c.want(mount("k", "counter"), "mounted", "revision", 2)
		c.close()
	}
	line := bytes.IndexByte(good, '\n') + 1
	joined := bytes.LastIndexByte(good[:marker], '\n') // the newline before the flush
	for _, damaged := range [][]byte{flip(line), flip(line + 90), flip(marker - 100), flip(marker), flip(joined)[:end]} {
		os.WriteFile(p.journal, damaged, 0o600)
		p.start("").refuses("corrupt")
		if !bytes.Equal(p.read(), damaged) {
			t.Fatal("the journal was touched")
		}
	}
	os.WriteFile(p.journal, []byte("someone's notes\n"), 0o600)
	p.start("").refuses("not a V5 journal")
}

func TestProjectCopies(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	c := p.start("")
	c.canvas()
	c.want(stroke(1), "committed")
	c.close()
	path := filepath.Join(p.dir, "p.skai.json")
	old, _ := os.ReadFile(path)
	shorter := p.read()
	c = p.start("")
	c.canvas()
	c.want(dispatch("p", "open", object{"conversation": "c"}), "opened")
	c.want(stroke(2), "committed")
	p.start("").refuses("in use")
	c.close()
	newer, _ := os.ReadFile(path)
	for _, stale := range [][]byte{old, nil} {
		os.Remove(path)
		if stale != nil {
			os.WriteFile(path, stale, 0o644)
		}
		p.start("").close()
		if got, _ := os.ReadFile(path); !bytes.Equal(got, newer) {
			t.Fatalf("not brought up to date: %s", got)
		}
	}
	// Foreign, edited, or newer than a journal that was cut back.
	journal := p.read()
	for _, x := range []struct{ file, journal []byte }{
		{[]byte(`{"mine":true}`), journal}, {bytes.Replace(newer, []byte(`"size":2`), []byte(`"size":5`), 1), journal}, {newer, shorter},
	} {
		os.WriteFile(path, x.file, 0o644)
		os.WriteFile(p.journal, x.journal, 0o600)
		c = p.start("")
		c.want(mount("p", "pencils"), "mounted", "copy", "conflict")
		c.close()
		if got, _ := os.ReadFile(path); !bytes.Equal(got, x.file) {
			t.Fatalf("overwrote it with %s", got)
		}
	}
	p.journal = filepath.Join(p.dir, "journal")
	p.start("").refuses("outside the project")
}

func TestProgramsDieWithTheSupervisor(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	pids := filepath.Join(t.TempDir(), "pids")
	p.install("sleeper", nil, nil, fmt.Sprintf(`module.exports = { initial() {}, step(state, e) {
  if (e.kind === 'restore') return { state, effects: [] }
  require('fs').appendFileSync(%q, process.pid + '\n')
  if (e.value === 'spin') for (;;);
  return { state, effects: [{ reply: {} }] } } }`, pids))
	c := p.start("")
	c.want(mount("idle", "sleeper"), "mounted")
	c.want(mount("busy", "sleeper"), "mounted")
	c.do(dispatch("idle", "go", nil))
	c.send(dispatch("busy", "go", "spin"))
	var lines []string
	deadline := time.Now().Add(30 * time.Second)
	for len(lines) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("programs did not start")
		}
		time.Sleep(10 * time.Millisecond)
		raw, _ := os.ReadFile(pids)
		lines = strings.Fields(string(raw))
	}
	c.cmd.Process.Kill()
	c.cmd.Process.Wait()
	for _, line := range lines {
		pid, _ := strconv.Atoi(line)
		for syscall.Kill(pid, 0) == nil {
			if time.Now().After(deadline) {
				syscall.Kill(pid, syscall.SIGKILL)
				t.Fatalf("program %d outlived its supervisor", pid)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}
