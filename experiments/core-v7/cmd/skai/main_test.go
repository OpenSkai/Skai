package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

type pt = [2]float64

func TestDrawnMarksAndIdentity(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	h, state := c.state("")
	same(t, "an empty canvas", []any{h, state}, []any{nil, nil})
	r := c.ok(draw(pt{100, 50}, pt{110, 45}))
	items := c.items().Items
	same(t, "the item", items, []item{{r.handle(), items[0].Thing, nil, 100, 50, 1}})
	mark := c.get(items[0].Thing)
	same(t, "the path", encode(mark.Value), encode(Object{"path": []pt{{0, 0}, {10, -5}}}))
	input := c.get(mark.Definition.Dependencies[0])
	same(t, "the producer", input.Definition.Producer, "input@1")
	same(t, "the request", input.Value["id"], r.ID)
	h, state = c.state("human")
	same(t, "what the human holds", state, holding(r.handle()))
	revision := c.get(h.(string))
	same(t, "the human's revision", []any{revision.Definition.Producer, revision.Definition.Dependencies, revision.Value, c.follows(h.(string))},
		[]any{"observer@1", []string{r.handle()}, Object{}, ""})
	same(t, "revisions", []string{c.follows(r.handle()), c.follows(items[0].Thing), c.follows(mark.Definition.Dependencies[0])}, []string{"", "none", "none"})

	second := c.ok(draw(pt{100, 50}, pt{110, 45})) // an identical gesture is another mark
	if c.items().Items[1].Thing == items[0].Thing {
		t.Fatal("two gestures made one mark")
	}
	same(t, "the next input's observer", c.get(c.get(c.items().Items[1].Thing).Definition.Dependencies[0]).Definition.Dependencies, []string{h.(string)})
	same(t, "the previous revision", c.follows(second.handle()), r.handle())

	word1 := c.ok(by("ai", put("word", Object{"text": "hello"}, nil))).handle()
	c.ok(put("char", Object{"letter": "h"}, at(r.handle(), 1, 2, 3)))
	items = c.items().Items
	word := c.get(items[2].Thing)
	same(t, "the word's letters", len(word.Definition.Dependencies), 5)
	same(t, "h", word.Definition.Dependencies[0], items[3].Thing)
	same(t, "l", word.Definition.Dependencies[2], word.Definition.Dependencies[3])
	same(t, "a letter's stroke", len(c.get(c.get(items[3].Thing).Definition.Dependencies[0]).Definition.Dependencies), 0)
	_, ai := c.state("ai")
	same(t, "what the ai holds", ai, holding(word1))

	held := c.ok(hold(items[0].Item, items[1].Item))
	h, state = c.state("human")
	same(t, "a hold", []any{h, state}, []any{held.handle(), holding(items[0].Item, items[1].Item)})
	c.ok(hold())
	_, state = c.state("human")
	same(t, "holding nothing", state, holding())
	c.close()
}

// extent is the smallest box around some ink.
func extent(ink [][][2]float64) (lo, hi pt) {
	lo, hi = pt{math.Inf(1), math.Inf(1)}, pt{math.Inf(-1), math.Inf(-1)}
	for _, line := range ink {
		for _, p := range line {
			for i := range p {
				lo[i], hi[i] = min(lo[i], p[i]), max(hi[i], p[i])
			}
		}
	}
	return lo, hi
}

func TestAlphabetAndSpacing(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	source, err := os.ReadFile("../../../../studio/Pencils/letters.js")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("node", "-e", `
		const alphabet = Function(process.argv[1].split('const glyphs')[0] + ';return alphabet')()
		console.log(JSON.stringify(Object.keys(alphabet)))`, string(source)).Output()
	var letters []string
	if json.Unmarshal(out, &letters) != nil || len(letters) < 90 {
		t.Fatal(err, letters)
	}
	word := c.ok(put("word", Object{"text": strings.Join(letters, "")}, nil))
	right := math.Inf(-1)
	var at []struct{ Dx, Dy, Scale float64 }
	m := c.get(c.items().Items[0].Thing)
	json.Unmarshal(encode(m.Value["at"]), &at)
	for i, char := range m.Definition.Dependencies {
		var strokes []struct{ Dx, Dy, Scale float64 }
		h := c.get(char)
		same(t, "the letter", h.Value["letter"], any(letters[i]))
		json.Unmarshal(encode(h.Value["at"]), &strokes)
		var ink [][][2]float64
		for k, s := range strokes {
			var v struct{ Path [][2]float64 }
			json.Unmarshal(encode(c.get(h.Definition.Dependencies[k]).Value), &v)
			for n := range v.Path {
				v.Path[n][0] += s.Dx + at[i].Dx
				v.Path[n][1] += s.Dy
			}
			ink = append(ink, v.Path)
		}
		lo, hi := extent(ink)
		if lo[0] <= right || lo[1] < -3 || hi[1] > 28 {
			t.Fatalf("%s sits at %v to %v, after %v", letters[i], lo, hi, right)
		}
		right = hi[0]
	}
	c.ok(remove(word.handle()))
	for _, text := range []any{"", "a b", "é", "a\n", 4, nil} {
		c.refused(put("word", Object{"text": text}, nil), "")
	}
	for _, letter := range []any{"", "ab", " ", "é", nil} {
		c.refused(put("char", Object{"letter": letter}, nil), "")
	}
	for _, path := range []any{nil, []pt{}, []any{[]any{1, "2"}}, []any{[]any{1}}, []pt{{1, 0}}, []pt{{0, 1e-9}, {0, 0}}} {
		c.refused(put("mark", Object{"path": path}, nil), "path")
	}
	c.close()
}

func nearly(t testing.TB, what string, got, want [][][2]float64) {
	t.Helper()
	// Combining and removing change the order, so compare as sets of lines.
	flat := func(ink [][][2]float64) []string {
		var out []string
		for _, line := range ink {
			s := ""
			for _, p := range line {
				s += fmt.Sprintf("%.6f,%.6f ", p[0]+1e-9, p[1]+1e-9)
			}
			out = append(out, s)
		}
		sort.Strings(out)
		return out
	}
	same(t, what, flat(got), flat(want))
}

// "hi", drawn by hand: three marks, two chars, one word.
func drawHi(c *child) (gestures []string) {
	c.t.Helper()
	var items []string
	for _, path := range [][]pt{{{300, 200}, {301, 230}}, {{300, 215}, {310, 210}, {311, 230}}, {{320, 215}, {320, 230}}, {{320, 205}}} {
		r := c.ok(draw(path...))
		gestures = append(gestures, r.ID)
		items = append(items, r.handle())
	}
	before := c.ink()
	h := c.ok(put("char", Object{"letter": "h"}, nil, items[0], items[1])).handle()
	nearly(c.t, "after the first char", c.ink(), before)
	i := c.ok(put("char", Object{"letter": "i"}, nil, items[2], items[3])).handle()
	c.ok(put("word", Object{"text": "hi"}, nil, h, i))
	nearly(c.t, "after the word", c.ink(), before)
	return gestures
}

func TestHandDrawnWordLeadsBackToItsGestures(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	c := j.open()
	gestures := drawHi(c)
	c.close()
	c = j.open()
	items := c.items().Items
	same(t, "the items", len(items), 1)
	word := c.get(items[0].Thing)
	same(t, "the text", word.Value["text"], any("hi"))
	var found []string
	for _, char := range word.Definition.Dependencies {
		for _, mark := range c.get(char).Definition.Dependencies {
			found = append(found, c.get(c.get(mark).Definition.Dependencies[0]).Value["id"].(string))
		}
	}
	same(t, "the gestures", found, gestures)
	c.close()
}

func TestPlaces(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	a := c.ok(draw(pt{10, 10}, pt{20, 20})).handle()
	b := c.ok(put("word", Object{"text": "on"}, at(a, 5, 5, 2))).handle()
	d := c.ok(put("mark", Object{"path": []pt{{0, 0}, {1, 0}}}, at(b, 10, 0, 3))).handle()
	before := c.ink()
	moved := c.ok(move(a, at(nil, 110, 60, 1))).handle()
	for i, line := range c.ink() {
		for k := range line {
			before[i][k][0] += 100
			before[i][k][1] += 50
		}
	}
	nearly(t, "things placed from it go along", c.ink(), before)
	_, human := c.state("human")
	same(t, "holding the move", human, holding(moved))
	c.refused(move(a, at(d, 0, 0, 1)), "itself")
	c.refused(move(a, at(a, 0, 0, 1)), "itself")
	c.refused(move(a, at("h/no", 0, 0, 1)), "no item")
	c.refused(move(a, at(nil, 0, 0, 0)), "scale")
	c.refused(dispatch("move", Object{"item": a}), "needs a place")
	c.refused(remove("h/no"), "no item")
	c.refused(dispatch("constructor", nil), "cannot")
	c.refused(put("nothing", nil, nil), "no core")
	c.refused(put("word", nil, nil, a, b), "chars only")
	c.refused(put("char", Object{"letter": "x"}, nil, a, a), "twice")
	c.refused(put("char", Object{"letter": "x"}, at(nil, 0, 0, 1), a), "no place")

	// Combined with the second placed from the first, at different scales.
	combined := c.get(c.ok(put("char", Object{"letter": "z"}, nil, d, a)).handle())
	same(t, "what was combined", combined.Definition.Dependencies[2:], []string{d, a, b})
	same(t, "its value", combined.Value, Object{"op": "place", "items": 2.0, "dx": 10.0, "dy": 0.0, "scale": 3.0})
	nearly(t, "combined", c.ink(), before)
	now := c.items().Items
	same(t, "the rest is attached further up", now[0].From, (*string)(nil))
	c.ok(remove(now[1].Item))
	c.ok(undo())
	nearly(t, "undone", c.ink(), before)
	c.ok(remove(b))
	same(t, "one left", len(c.items().Items), 1)
	c.close()
}

func TestUndoThenAnotherChange(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	c := j.open()
	c.refused(undo(), "nothing to undo")
	a := c.ok(draw(pt{1, 1})).handle()
	b := c.ok(draw(pt{2, 2})).handle()
	same(t, "undo", c.ok(undo()).Value["handle"], any(a))
	_, held := c.state("human")
	same(t, "held after undo", held, holding(a))
	d := c.ok(draw(pt{3, 3})).handle()
	same(t, "what it continues from", c.follows(d), a)
	c.get(b) // still there
	same(t, "undo", c.ok(undo()).Value["handle"], any(a))
	same(t, "undo to the start", c.ok(undo()).Value["handle"], nil)
	h, _ := c.state("")
	same(t, "the start", h, nil)
	c.refused(undo(), "nothing to undo")
	_, held = c.state("human")
	same(t, "held after the last undo", held, holding())
	c.close()
	c = j.open()
	h, _ = c.state("")
	same(t, "after a restart", h, nil)
	c.ok(draw(pt{4, 4}))
	c.close()
}

func TestRequests(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	c := j.start("")
	q := draw(pt{1, 1})
	c.refused(q, "not mounted")
	c.refused(ask("mount", Object{"name": "c", "app": "none"}), "")
	c.refused(ask("mount", Object{"name": "../c", "app": "canvas"}), "needs a name")
	c.mount("c", "canvas")
	c.mount("c", "canvas")
	first := c.ok(q)
	c.ok(draw(pt{2, 2}))
	same(t, "a retry", c.ok(q), first)
	size := len(j.read())
	c.refused(by("ai", Object{"id": q["id"], "op": q["op"], "args": q["args"]}), "different request")
	c.refused(by("canvas", draw(pt{1, 1})), "not an observer")
	c.refused(ask("jump", Object{"target": "c"}), "unknown operation")
	c.refused(ask("read", Object{"target": "c", "handle": "h/no"}), "no handle")
	c.refused(hold("h/no"), "no handle")
	observer, _ := c.state("human")
	c.refused(hold(observer.(string)), "revisions of the root")
	c.refused(hold(c.items().Items[0].Thing), "revisions of the root")
	c.refused(ask("hold", Object{"target": "c"}), "a list of handles")
	same(t, "the journal after refusals", len(j.read()), size)
	c.in.Write([]byte("nonsense\n"))

	// Text that JSON encoders disagree about.
	odd := "<&>\u2028\U0001F600\uffff\x7f\\\""
	r := c.ok(put("mark", Object{"path": []pt{{math.Copysign(0, -1), 0}, {1e21, 5e-324}, {1e-7, -1e-7}}, odd: odd}, nil))
	c.mount("d", "canvas") // a second one has its own state
	thing := c.items().Items[2].Thing
	c.refused(ask("read", Object{"target": "d", "handle": thing}), "no handle")
	_, live := c.state("")
	c.close()
	c = j.open()
	_, again := c.state("")
	same(t, "after a restart", again, live)
	input := c.do(ask("read", Object{"target": "c", "handle": c.get(thing).Definition.Dependencies[0]}))
	args := input.Value["value"].(map[string]any)["args"].(map[string]any)["args"].(map[string]any)["args"].(map[string]any)
	same(t, "odd text", args[odd], any(odd))
	same(t, "the revision", c.items().Items[2].Item, r.handle())
	j.start("").refuses("in use")
	c.close()
}

// A core of ours that misbehaves on request, by writing its own commit.
const rogue = `
const { writeSync } = require('fs')
module.exports = {
  *make(state, { op, args, input }) {
    if (op === 'exit') process.exit()
    if (op === 'raw') writeSync(3, args.line + '\n')
    if (op === 'nan') return { value: { x: 0 / 0 } }
    if (op === 'late') { yield { core: 'part', args: { n: args.n } }; throw Error('halfway') }
    return { value: { op }, parts: [input] }
  },
  add: (state = 0, made) => { if (made.value.op === 'bad') throw Error('cannot add'); return state + 1 },
}`

func (c *child) rogue(op string, args Object) Object {
	return ask("dispatch", Object{"target": "r", "op": op, "args": args})
}

func TestBrokenCommitsAndCores(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	j.app(map[string]string{
		"rogue/app.json":       `{"name":"rogue","version":1,"root":"rogue"}`,
		"rogue/cores/rogue.js": rogue,
		"rogue/cores/part.js":  `exports.make = function* (s, { args }) { return { value: args } }`,
	})
	c := j.start("")
	c.mount("r", "rogue")
	one := c.ok(c.rogue("good", nil)).handle()
	two := c.ok(c.rogue("good", nil)).handle()
	size := len(j.read())
	content := func(value string, deps ...string) string {
		return string(encode(Object{"definition": Object{"producer": "x@1", "dependencies": append([]string{}, deps...)}, "value": value}))
	}
	after := func(previous any) string {
		return string(encode(Object{"definition": Object{"producer": "x@1", "dependencies": []string{}, "previous": previous}, "value": 1}))
	}
	nameOf := func(raw string) string {
		h, err := parse(Raw(raw))
		if err != nil {
			t.Fatal(err)
		}
		return h.name
	}
	commit := func(handles, moves string) string {
		return `{"handles":[` + handles + `],"moves":` + moves + `,"value":{"status":"ok"}}`
	}
	free := content("free")
	for name, line := range map[string]string{
		"not recorded":        commit(content("a", "h/no"), `{}`),
		"which is not":        commit(content("a", nameOf(free))+","+free, `{}`), // in the wrong order
		"to something not":    commit(free, `{"rogue":"h/no"}`),
		"does not follow":     commit(after(one), `{"rogue":"`+nameOf(after(one))+`"}`),
		"not follow":          commit(after(nil), `{"rogue":"`+nameOf(after(nil))+`"}`),
		"follow its":          commit(free, `{"rogue":"`+nameOf(free)+`"}`),
		"that no holder":      commit(after(two), `{}`),
		"previous is not":     commit(after(4), `{}`),
		"the wrong way":       commit("", `{"rogue":"`+one+`"}`),
		"not a handle":        commit(`{"definition":{"producer":"x@1","dependencies":[]}}`, `{}`),
		"no reply":            `{"handles":[],"moves":{}}`,
		"invalid character":   `nonsense`,
		"something not recor": commit("", `{"rogue":null}`),
	} {
		c.refused(c.rogue("raw", Object{"line": line}), name)
	}
	c.refused(c.rogue("exit", nil), "exited")
	c.refused(c.rogue("late", Object{"n": 1}), "halfway")
	c.refused(c.rogue("nan", nil), "not JSON")
	c.refused(c.rogue("bad", nil), "cannot add")
	same(t, "the journal", len(j.read()), size)
	r := c.do(ask("state", Object{"target": "r"}))
	same(t, "the state", []any{r.Value["handle"], r.Value["state"]}, []any{two, 2.0})
	c.ok(c.rogue("good", nil))
	for name, files := range map[string]map[string]string{
		"input":    {"input/app.json": `{"name":"a","version":1,"root":"rogue"}`, "input/cores/rogue.js": rogue, "input/cores/input.js": rogue},
		"observer": {"observer/app.json": `{"name":"a","version":1,"root":"rogue"}`, "observer/cores/rogue.js": rogue, "observer/cores/observer.js": rogue},
		"rootless": {"rootless/app.json": `{"name":"a","version":1,"root":"observer"}`, "rootless/cores/rogue.js": rogue},
	} {
		k := newJournal(t)
		k.app(files)
		d := k.start("")
		d.refused(ask("mount", Object{"name": "x", "app": name}), "core")
		d.close()
	}
	c.close()
}

// A core sees exactly what is recorded, and cannot reach the observer's core.
func TestWhatAYieldReturns(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	j.app(map[string]string{
		"canvas/cores/leak.js": `exports.make = function* () { return { value: {}, parts: [], shift: [1, 2], hold: [] } }`,
		"canvas/cores/ask.js": `exports.make = function* (s, { input }) {
  return { value: { keys: Object.keys(yield { core: 'leak', op: 'make' }).sort() }, parts: [input] }
}`,
	})
	c := j.open()
	c.ok(put("ask", nil, nil))
	same(t, "the fields", c.get(c.items().Items[0].Thing).Value["keys"], any([]any{"definition", "handle", "value"}))
	c.refused(put("observer", Object{"handles": []string{}}, nil), "no core")
	c.close()
}

func TestRefusalDeepInAWordLeavesNothing(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	// A char core that breaks on one letter, after others were made.
	broken, _ := os.ReadFile("../../apps/canvas/cores/char.js")
	j.app(map[string]string{"canvas/cores/char.js": strings.Replace(string(broken), "const marks = []", "const marks = []; if (letter === 'x') throw Error('broke')", 1)})
	c := j.open()
	first := c.ok(draw(pt{1, 1}))
	size := len(j.read())
	q := put("word", Object{"text": "hex"}, nil)
	c.refused(q, "broke")
	c.refused(put("word", Object{"text": "hé"}, nil), "alphabet")
	h, _ := c.state("")
	same(t, "the revision", h, any(first.handle()))
	same(t, "the journal", len(j.read()), size)
	c.close()
	c = newJournalAt(j).open() // the same request, with a core that works
	c.ok(q)
	c.close()
}

func newJournalAt(j journal) journal { j.apps = "../../apps"; return j }

func TestNewCoreIsOnlyAFile(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	c := j.open()
	c.ok(draw(pt{1, 1}, pt{5, 5}))
	c.ok(put("word", Object{"text": "go"}, at(nil, 30, 0, 1)))
	c.refused(put("arrow", Object{"path": []pt{{0, 0}, {6, 0}}}, at(nil, 3, 4, 1)), "no core")
	c.close()
	j.app(map[string]string{
		"canvas/cores/arrow.js": `
exports.make = function* (state, { args, input }) {
  const line = yield { core: 'mark', op: 'make', args }
  return { value: { points: 'end' }, parts: [line.handle] }
}`,
		"canvas/cores/pair.js": `
exports.make = function* (state, { args, parts }) { return { value: { at: args.at }, parts } }`,
	})
	c = j.open()
	c.ok(put("arrow", Object{"path": []pt{{0, 0}, {6, 0}}}, at(nil, 3, 4, 1)))
	items := c.items().Items
	same(t, "where it was drawn", []float64{items[2].Dx, items[2].Dy}, []float64{3, 4})
	before := c.ink()
	c.ok(put("pair", nil, nil, items[0].Item, items[1].Item)) // of a mark and a word
	nearly(t, "paired", c.ink(), before)
	c.close()
}

func TestLiveStateIsRestartedState(t *testing.T) {
	t.Parallel()
	for seed := range int64(4) {
		j, r := newJournal(t), rand.New(rand.NewSource(seed))
		c := j.open()
		n := func() float64 { return math.Round(r.Float64()*2000-1000) / 8 }
		for step := range 120 {
			items := c.items().Items
			var from any
			pick := func() item { return items[r.Intn(len(items))] }
			if len(items) > 0 && r.Intn(2) == 0 {
				from = pick().Item
			}
			before := c.ink()
			still := false
			var q Object
			switch k := r.Intn(8); {
			case k < 2 || len(items) < 3:
				q = put("mark", Object{"path": []pt{{0, 0}, {n(), n()}}}, at(from, n(), n(), 1+r.Float64()))
			case k == 2:
				q = put([]string{"word", "char"}[step%2], Object{"text": "ab", "letter": "c"}, at(from, n(), n(), 0.5))
			case k == 3:
				q = move(pick().Item, at(from, n(), n(), 2))
			case k == 4:
				gone := pick()
				if r.Intn(3) > 0 {
					continue
				}
				q = remove(gone.Item)
			case k == 5:
				q = undo()
			default:
				a, b := pick(), pick()
				q, still = put("char", Object{"letter": "q"}, nil, a.Item, b.Item), true
			}
			res := c.do(q)
			if res.Value["status"] == "ok" && still {
				nearly(t, "combined", c.ink(), before)
			} else if res.Value["status"] != "ok" {
				nearly(t, "refused", c.ink(), before)
			}
			if step%30 == 29 {
				h, live := c.state("")
				_, held := c.state("human")
				c.close()
				c = j.open()
				h2, again := c.state("")
				_, held2 := c.state("human")
				same(t, "after a restart", []any{h2, again, held2}, []any{h, live, held})
			}
		}
		c.close()
	}
}

func TestSyncCost(t *testing.T) {
	t.Parallel()
	base := newJournal(t)
	c := base.open()
	a := c.ok(draw(pt{1, 1})).handle()
	c.close()
	run := func(make func() Object, n int) int {
		j := base.clone(t)
		path := filepath.Join(t.TempDir(), "stats")
		c := j.open("-stats", path)
		for range n {
			c.ok(make())
		}
		c.close()
		raw, _ := os.ReadFile(path)
		var s struct{ Syncs, Flushed_bytes, Steps int }
		if json.Unmarshal(raw, &s) != nil || s.Flushed_bytes != len(j.read()) || s.Steps == 0 {
			t.Fatalf("%s for %d bytes", raw, len(j.read()))
		}
		return s.Syncs
	}
	for name, make := range map[string]func() Object{
		"mark": func() Object { return draw(pt{1, 1}) },
		"word": func() Object { return put("word", Object{"text": "hello"}, nil) },
		"move": func() Object { return move(a, at(nil, 5, 5, 1)) },
		"hold": func() Object { return hold(a) },
	} {
		if got := run(make, 6) - run(make, 1); got != 5 {
			t.Errorf("%s: 5 changes took %d syncs", name, got)
		}
	}
}

// Kill a copy of the same canvas at every step of a session, kill the reopening
// too, then check the third.
func TestKillAtEveryStep(t *testing.T) {
	base := newJournal(t)
	c := base.open()
	var drawn []string
	for i := range 3 {
		drawn = append(drawn, c.ok(draw(pt{float64(10 * i), 0}, pt{float64(10 * i), 20})).handle())
	}
	c.ok(move(drawn[2], at(drawn[0], 5, 5, 1)))
	before, start := c.state("")
	was, wasHeld := c.state("human")
	c.close()
	for name, make := range map[string]func() Object{
		"mark":   func() Object { return draw(pt{7, 7}, pt{8, 8}) },
		"word":   func() Object { return put("word", Object{"text": "hello"}, nil) },
		"char":   func() Object { return put("char", Object{"letter": "n"}, nil, drawn[0], drawn[1]) },
		"move":   func() Object { return move(drawn[1], at(drawn[0], 9, 9, 2)) },
		"remove": func() Object { return remove(drawn[0]) },
		"undo":   undo,
		"hold":   func() Object { return hold(drawn[0]) },
	} {
		for _, flags := range [][]string{nil, {"-lose-unflushed"}} {
			t.Run(name+strings.Join(flags, ""), func(t *testing.T) {
				t.Parallel()
				mount := ask("mount", Object{"name": "c", "app": "canvas"})
				for n := 1; ; n++ {
					j, q := base.clone(t), make()
					var promised *reply
					session := func(at int) bool {
						c := j.start("", append([]string{"-crash-at", strconv.Itoa(at)}, flags...)...)
						if c.try(mount) != nil {
							if r := c.try(q); r != nil {
								if promised != nil {
									same(t, "a second reply", r, promised)
								}
								promised = r
							}
						}
						return c.killed()
					}
					finished := !session(n)
					if !finished {
						session(1 + n*7%20)
					}
					// Whole or absent, before anything is retried.
					c := j.open()
					now, held := c.state("human")
					h, state := c.state("")
					absent := h == before
					if absent {
						same(t, "the state", state, start)
						if name != "hold" {
							same(t, "what is held", []any{now, held}, []any{was, wasHeld})
						}
					} else {
						c.get(h.(string))
						same(t, "what is held", held, holding(h))
					}
					r := c.ok(q)
					if promised != nil {
						same(t, "a retry", r, promised)
						if name != "hold" && absent {
							t.Fatalf("step %d: a promised change is gone", n)
						}
					}
					h2, state2 := c.state("")
					if !absent {
						same(t, "a retry's effect", []any{h2, state2}, []any{h, state})
						now2, held2 := c.state("human")
						same(t, "a retry's hold", []any{now2, held2}, []any{now, held})
					}
					holder := ""
					if name == "hold" {
						holder = "human"
					}
					got, _ := c.state(holder)
					same(t, "the reply's handle", got, r.Value["handle"])
					// Applied once: these revisions came straight from the old ones.
					if name != "undo" && name != "hold" {
						same(t, "the revision before", any(c.follows(h2.(string))), before)
					}
					observer, _ := c.state("human")
					same(t, "the observer's revision before", any(c.follows(observer.(string))), was)
					c.close()
					same(t, "commits", bytes.Count(j.read(), []byte(fmt.Sprintf(`"kind":"commit","target":"c","id":"%s"`, q["id"]))), 1)
					if finished {
						if n < 20 {
							t.Fatalf("only %d steps", n)
						}
						t.Logf("%d steps", n-1)
						return
					}
				}
			})
		}
	}
}

func TestKillDuringTheFirstSession(t *testing.T) {
	t.Parallel()
	for _, flags := range [][]string{nil, {"-lose-unflushed"}} {
		for n := 1; ; n++ {
			j, q := newJournal(t), draw(pt{1, 1})
			c := j.start("", append([]string{"-crash-at", strconv.Itoa(n)}, flags...)...)
			if c.try(ask("mount", Object{"name": "c", "app": "canvas"})) != nil {
				c.try(q)
			}
			killed := c.killed()
			c = j.open()
			c.ok(q)
			same(t, "the marks", len(c.items().Items), 1)
			c.close()
			if !killed {
				break
			}
		}
	}
}

func TestWriteAndSyncFailures(t *testing.T) {
	t.Parallel()
	for _, op := range []string{"write", "sync"} {
		for n := 0; ; n++ {
			j := newJournal(t)
			c := j.start(fmt.Sprintf("%s:%d", op, n))
			script := []Object{ask("mount", Object{"name": "c", "app": "canvas"}), draw(pt{1, 1}), draw(pt{2, 2})}
			var promised []*reply
			for _, q := range script {
				r := c.try(q)
				if r == nil {
					break
				}
				promised = append(promised, r)
			}
			c.in.Close()
			if c.cmd.Wait() == nil {
				if n < 3 {
					t.Fatalf("only %d %ss", n, op)
				}
				break
			}
			if !strings.Contains(c.stderr.String(), "injected") {
				t.Fatal(c.stderr.String())
			}
			c = j.open()
			for i, q := range script[1:] {
				if r := c.ok(q); i+1 < len(promised) {
					same(t, "a retry", r, promised[i+1])
				}
			}
			same(t, "the marks", len(c.items().Items), 2)
			c.close()
		}
	}
}

func TestJournalDamage(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	c := j.open()
	c.ok(draw(pt{1, 1}))
	whole := j.read()
	q := draw(pt{2, 2})
	c.ok(q)
	c.close()
	good := j.read()
	last := len(whole) // where the second commit starts
	flush := last + bytes.IndexByte(good[last:], '\n') + 1
	flip := func(at int) []byte {
		b := bytes.Clone(good)
		b[at] ^= 1
		return b
	}
	for _, damaged := range [][]byte{
		good[:last], good[:last+1], good[:flush-1], flip(last + 70)[:flush], append(bytes.Clone(whole), "garbage\n\x00"...),
	} {
		os.WriteFile(j.path, damaged, 0o600)
		c := j.open()
		same(t, "the marks", len(c.items().Items), 1)
		c.ok(q)
		same(t, "the marks", len(c.items().Items), 2)
		c.close()
		j.open().close() // what was kept is sound
	}
	for _, damaged := range [][]byte{flip(len(header)), flip(len(header) + 90), flip(last - 100), flip(last + 70), flip(flush - 1)} {
		os.WriteFile(j.path, damaged, 0o600)
		j.start("").refuses("corrupt")
		same(t, "the journal", bytes.Equal(j.read(), damaged), true)
	}
	os.WriteFile(j.path, []byte("someone's notes\n"), 0o600)
	j.start("").refuses("not a V7 journal")
}

func TestApplicationsDieWithTheSupervisor(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	j.app(map[string]string{
		"stuck/app.json":       `{"name":"stuck","version":1,"root":"stuck"}`,
		"stuck/cores/stuck.js": `module.exports = { *make() { console.error('pid ' + process.pid); for (;;); }, add() {} }`,
	})
	c := j.start("")
	c.mount("s", "stuck")
	c.in.Write(append(encode(ask("dispatch", Object{"target": "s", "op": "x", "args": Object{}})), '\n'))
	time.Sleep(700 * time.Millisecond)
	c.cmd.Process.Kill()
	if !c.killed() {
		t.Fatal("not killed")
	}
	pid := strings.TrimSpace(strings.TrimPrefix(c.stderr.String(), "pid "))
	time.Sleep(time.Second)
	if n, err := strconv.Atoi(pid); err != nil || exec.Command("kill", "-0", pid).Run() == nil {
		t.Fatalf("application %d is still running (%v)", n, err)
	}
}
