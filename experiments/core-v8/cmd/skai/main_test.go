package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Every handle of one act, worked out here from the spec.
func TestHandlesOfAnAct(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	begin, items := c.state()
	same(t, "the beginning", []any{begin, items}, []any{nameOf("canvas"), []item{}})
	actor := nameOf(Object{"actor": "human"})
	c.refused(by("ai", ask("frame", Object{"target": "c", "of": []string{"human"}})), "nothing here")
	f := c.given("human")
	same(t, "a frame", f, nameOf(Object{"frame": []string{"canvas", "human"}}, actor, begin, actor))
	v := c.lands(act("human", f, draw(pt{100, 50}, pt{110, 45})))
	thing := nameOf(Object{"path": []pt{{0, 0}, {10, -5}}})
	output := nameOf(Object{"op": "place", "dx": 100, "dy": 50}, thing)
	done := nameOf("run", actor, f, output)
	same(t, "the version", v, nameOf(Object{"set": []any{Object{"thing": 2, "from": 0, "dx": 100, "dy": 50}}}, begin, done, thing))
	now, items := c.state()
	same(t, "the state", []any{now, items}, []any{v, []item{{v, v, thing, center, 100, 50, false}}})
	core := nameOf(Object{"core": "canvas", "app": "canvas", "version": 1})
	c.get(nameOf("run", core, nameOf("act", begin, done), v))
	work := nameOf("work", actor, v)
	next := c.given("human")
	same(t, "the next frame", c.get(next).Parts, []string{actor, v, work})
	same(t, "the same frame", c.given("human"), next)

	// A lost one is recorded in the same way.
	lost := c.loses(act("human", next, h(Object{"op": "jump"})), "cannot jump")
	done = nameOf("run", actor, next, nameOf(Object{"op": "jump"}))
	same(t, "lost", lost, nameOf(Object{"lost": "the canvas cannot jump"}, done))
	c.get(nameOf("run", core, nameOf("act", v, done), lost))
	same(t, "after losing", c.get(c.given("human")).Parts, []string{actor, v, nameOf("work", work, lost)})

	// A core's run, and the word it made.
	w := c.does("ai", write("lol", 0, 0))
	word := c.get(c.get(w).Parts[2])
	same(t, "one l", word.Parts[0], word.Parts[2])
	c.get(nameOf("run", nameOf(Object{"core": "word", "app": "canvas", "version": 1}), nameOf(Object{"text": "lol"}), word.Handle))
	c.get(nameOf("run", nameOf(Object{"core": "char", "app": "canvas", "version": 1}), nameOf(Object{"letter": "l"}), word.Parts[0]))
	_, old := c.state(v)
	same(t, "an old state", old, []item{{v, v, thing, center, 100, 50, false}})
	_, old = c.state(begin)
	same(t, "the first state", old, []item{})
	c.close()
}

func TestSituation1RaceForOneThing(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	a := c.does("human", draw(pt{0, 0}))
	you, ai := c.given("human"), c.given("ai")
	moved := c.lands(act("human", you, move(a, 5, 5)))
	lost := c.loses(act("ai", ai, move(a, 9, 9)), "changed since", moved)
	next := c.given("ai")
	work := c.get(c.get(next).Parts[2])
	same(t, "the loss in the next frame", work.Parts[1], lost)
	_, seen := c.state(c.get(next).Parts[1])
	same(t, "the last in the next frame", seen[0].Last, moved)
	c.lands(act("ai", next, move(moved, 9, 9)))
	c.close()
}

func TestSituation2OldFrameElsewhere(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	question := c.does("human", write("why", 0, 0))
	ai := c.given("ai")
	for i := range 50 {
		c.does("human", draw(pt{float64(i), 0}))
	}
	c.lands(act("ai", ai, write("because", 0, 30, question)))
	c.close()
}

func TestSituation3LeaningOnWhatLeft(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	a := c.does("human", draw(pt{0, 0}))
	you, ai := c.given("human"), c.given("ai")
	c.lands(act("ai", ai, remove(a)))
	lost := c.loses(act("human", you, place(mark(pt{}, pt{3, 4}), 1, 1, a)), "no longer on the canvas")
	output := c.get(c.get(c.get(lost).Parts[0]).Parts[2])
	same(t, "the note", c.get(output.Parts[0]).field("path"), any([]any{[]any{0.0, 0.0}, []any{3.0, 4.0}}))
	// Having moved is fine.
	b := c.does("human", draw(pt{0, 0}))
	ai = c.given("ai")
	c.does("human", move(b, 5, 5))
	c.lands(act("ai", ai, place(mark(pt{}), 1, 1, b)))
	c.close()
}

func TestSituation4Undo(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	a := c.does("human", draw(pt{0, 0}))
	b := c.does("ai", draw(pt{9, 9}))
	c.loses(act("ai", c.given("ai"), undo(a)), "only whoever", a)
	u := c.does("human", undo(a))
	items := c.items()
	same(t, "what is left", []any{len(items), items[0].Item}, []any{1, b})
	c.loses(act("ai", c.given("ai"), undo(u)), "only whoever")
	c.loses(act("human", c.given("human"), undo(a)), "changed since")
	c.close()
}

func TestSituation5And6SameThingTwice(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	c.does("human", write("hello", 0, 0))
	c.does("ai", write("hello", 0, 50))
	c.does("human", draw(pt{1, 1}, pt{2, 2}))
	c.does("human", draw(pt{1, 1}, pt{2, 2}))
	i := c.items()
	same(t, "one word and one mark", []string{i[0].Thing, i[2].Thing}, []string{i[1].Thing, i[3].Thing})
	acts := map[string]string{}
	for _, i := range i {
		done := c.get(c.get(i.Item).Parts[1])
		acts[done.Handle] = c.get(done.Parts[0]).field("actor").(string)
	}
	same(t, "four acts", len(acts), 4)
	same(t, "the second word's author", acts[c.get(i[1].Item).Parts[1]], "ai")
	c.close()
}

// makers follows an item to every act that shaped it: from a version to its act,
// and from there to the versions the act named, or that an undo put back.
func (c *child) makers(version string, found map[string]string) {
	parts := c.get(version).Parts
	if len(parts) < 2 {
		return
	}
	run := c.get(parts[1])
	if _, ok := found[run.Parts[1]]; run.Value != "run" || ok {
		return
	}
	found[run.Parts[1]] = c.get(run.Parts[0]).field("actor").(string)
	for _, p := range c.get(run.Parts[2]).Parts {
		c.makers(p, found)
	}
}

func TestSituation7WordLeadsBackToItsActors(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	c := j.open()
	frames := map[string]string{} // to who was given it
	var lasts []string
	draws := func(who string, path ...pt) string {
		f := c.given(who)
		frames[f] = who
		return c.lands(act(who, f, draw(path...)))
	}
	lasts = append(lasts, draws("human", pt{300, 200}, pt{301, 230}), draws("ai", pt{300, 215}, pt{310, 210}, pt{311, 230}),
		draws("eve", pt{320, 215}, pt{320, 230}), draws("human", pt{320, 205}))
	lasts[3] = c.does("bob", move(lasts[3], 321, 205))
	before := c.ink()
	hh := c.does("ai", combine("char", Object{"letter": "h"}, lasts[0], lasts[1]))
	i := c.does("ai", combine("char", Object{"letter": "i"}, lasts[2], lasts[3]))
	word := c.does("human", combine("word", Object{"text": "hi"}, hh, i))
	nearly(t, "combined", c.ink(), before)
	c.close()
	c = j.open()
	items := c.items()
	same(t, "one item", len(items), 1)
	same(t, "the text", c.get(items[0].Thing).field("text"), any("hi"))
	found := map[string]string{}
	c.makers(word, found)
	for f, who := range frames {
		same(t, "who was given "+f, found[f], who)
	}
	same(t, "all the acts", len(found), 8)
	c.close()
}

// newJournalWith has n marks on its canvas.
func newJournalWith(t testing.TB, n int) journal {
	j := newJournal(t)
	c := j.start("nosync:0")
	c.mount("c", "canvas")
	for i := range n {
		c.does("human", draw(pt{float64(100 + i%800), 100}, pt{float64(110 + i%800), 120}))
	}
	c.close()
	return j
}

func TestSituation8StrokeCost(t *testing.T) {
	t.Parallel()
	var costs []int
	for _, n := range []int{10, 2000} {
		j := newJournalWith(t, n)
		c := j.open()
		c.does("human", draw(pt{500, 100}, pt{510, 120})) // the open may have synced
		size, start := len(j.read()), time.Now()
		c.does("human", draw(pt{500, 100}, pt{510, 120}))
		t.Logf("a frame and a stroke on %d items: %v", n+1, time.Since(start))
		costs = append(costs, len(j.read())-size)
		start = time.Now()
		c.does("human", undo(c.items()[0].Item)) // its state is not kept, so it is built again
		t.Logf("undoing the first of them: %v", time.Since(start))
		c.close()
	}
	t.Logf("bytes: %v", costs)
	if d := float64(costs[1]) / float64(costs[0]); d > 1.1 || d < 0.9 {
		t.Fatal(costs)
	}
}

func TestSituation8RemovalCost(t *testing.T) {
	t.Parallel()
	costs := map[int][2]int{}
	for _, n := range []int{3, 300} {
		j := newJournal(t)
		c := j.start("nosync:0")
		c.mount("c", "canvas")
		a := c.does("human", draw(pt{0, 0}))
		for i := range n {
			c.does("human", place(mark(pt{}), float64(i), 5, a))
		}
		size := func(output any) (string, int) {
			f := c.given("human")
			was := len(j.read())
			return c.lands(act("human", f, output)), len(j.read()) - was
		}
		removed, there := size(remove(a))
		_, back := size(undo(removed))
		costs[n] = [2]int{there, back}
		c.close()
	}
	t.Log(costs)
	for i := range 2 {
		if d := costs[300][i] - costs[3][i]; d < -20 || d > 20 { // the numbers of records are longer
			t.Fatal(costs)
		}
	}
}

// extent is the smallest box around some ink.
func extent(ink [][]pt) (lo, hi pt) {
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
	c.does("human", write(strings.Join(letters, ""), 0, 0))
	type places struct{ At []struct{ Dx, Dy float64 } }
	var at places
	m := c.get(c.items()[0].Thing)
	json.Unmarshal(encode(m.Value), &at)
	right := math.Inf(-1)
	for i, char := range m.Parts {
		var strokes places
		l := c.get(char)
		same(t, "the letter", l.field("letter"), any(letters[i]))
		json.Unmarshal(encode(l.Value), &strokes)
		var ink [][]pt
		for k, s := range strokes.At {
			var v struct{ Path []pt }
			json.Unmarshal(encode(c.get(l.Parts[k]).Value), &v)
			same(t, "a stroke's start", v.Path[0], pt{})
			for n := range v.Path {
				v.Path[n][0] += s.Dx + at.At[i].Dx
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
	f := c.given("human")
	uses := func(core string, args any) Object {
		return act("human", f, h(Object{"op": "place", "core": core, "args": args}))
	}
	for _, text := range []any{"", "a b", "é", "a\n", 4, nil} {
		c.loses(uses("word", Object{"text": text}), "")
	}
	for _, letter := range []any{"", "ab", " ", "é", nil} {
		c.loses(uses("char", Object{"letter": letter}), "")
	}
	c.loses(uses("nothing", nil), "no core")
	c.loses(uses("canvas", "act"), "")
	c.loses(uses("word", nil), "")
	c.close()
}

func nearly(t testing.TB, what string, got, want [][]pt) {
	t.Helper()
	// Combining and removing change the order, so compare as sets of lines.
	flat := func(ink [][]pt) []string {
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

func TestPlaces(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	a := c.does("human", draw(pt{10, 10}, pt{20, 20}))
	b := c.does("human", write("on", 5, 5, a))
	d := c.does("human", place(mark(pt{}, pt{1, 0}), 10, 0, b))
	before := c.ink()
	a2 := c.does("human", move(a, 110, 60))
	for i, line := range c.ink() {
		for k := range line {
			before[i][k][0] += 100
			before[i][k][1] += 50
		}
	}
	nearly(t, "things placed from it go along", c.ink(), before)
	loses := func(output Object, why string, now ...string) {
		t.Helper()
		c.loses(act("human", c.given("human"), output), why, now...)
	}
	loses(move(a2, 0, 0, d), "itself", a2, d)
	loses(move(a2, 0, 0, a), "itself", a2)
	loses(move(a2, 0, 0, a2), "in your frame", a2)
	loses(h(Object{"op": "move", "dx": "1"}, a2), "numbers", a2)
	loses(h(Object{"op": "move"}), "takes")
	loses(h(Object{"op": "remove"}, a2, b), "takes")
	loses(h(Object{"op": "place"}), "takes")
	loses(h("move", a2), "cannot")
	loses(h(nil), "cannot")
	loses(h(Object{"op": "constructor"}), "cannot")
	loses(move(c.items()[0].Thing, 1, 1), "not on the canvas")
	loses(remove(nameOf("canvas")), "not on the canvas")
	loses(combine("char", Object{"letter": "x"}, a2, a2), "twice", a2)
	loses(combine("char", Object{"letter": "x"}), "takes")
	loses(combine("char", nil, a2), "object", a2)
	loses(combine("char", Object{"letter": "x"}, b), "marks only")
	loses(combine("word", Object{}, a2), "chars only")
	c.close()
}

func TestCombineRemoveAndUndoKeepPositions(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	p := c.does("human", draw(pt{100, 0}, pt{101, 0}))
	a := c.does("human", place(mark(pt{}, pt{1, 1}), 10, 10, p))
	b := c.does("human", place(mark(pt{}, pt{2, 2}), 5, 0, a))
	note := c.does("ai", write("note", 3, 3, a))
	before := c.ink()
	_, was := c.state()
	n := c.does("human", combine("char", Object{"letter": "x"}, b, a)) // b is placed from a
	nearly(t, "combined", c.ink(), before)
	now, _ := c.state()
	_, items := c.state(now)
	want := append([]item{}, was...)
	for _, i := range []int{1, 2} {
		want[i].Last, want[i].Gone = n, true
	}
	same(t, "the rest is untouched", items[:4], want)
	same(t, "where it is", items[4], item{n, n, items[4].Thing, a, 5, 0, false})

	u := c.does("human", undo(n))
	_, items = c.state()
	same(t, "exactly as it was", items[:4], was)
	same(t, "gone as of the undo", items[4], item{n, u, items[4].Thing, a, 5, 0, true})
	again := c.does("human", undo(u))
	_, items = c.state()
	same(t, "combined again", items[:4], want)
	same(t, "as it was made", c.find(n).Last, n)
	c.does("human", undo(again))
	_, items = c.state()
	same(t, "and undone", items[:4], was)

	// A removal goes no further than the thing.
	r := c.does("human", remove(p))
	nearly(t, "without p", c.ink(), remaining(before, pt{100, 0}))
	c.does("ai", move(note, 0, 99))
	c.does("human", undo(r))
	same(t, "the note stays where it was moved", c.find(note).Dy, 99.0)
	same(t, "and hangs where it did", c.find(note).From, a)
	c.close()
}

func TestSituation9UndoWalksBack(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	a := c.does("human", draw(pt{1, 1}))
	moved := c.does("human", move(a, 5, 5))
	first := c.does("human", undo(moved))
	same(t, "as it was", c.find(a), item{a, a, c.find(a).Thing, center, 1, 1, false})
	second := c.does("human", undo(a))
	same(t, "gone", len(c.items()), 0)
	c.does("human", undo(second))
	same(t, "back", c.find(a).Dx, 1.0)
	c.does("human", undo(first))
	same(t, "where it was moved", []any{c.find(a).Dx, c.find(a).Last}, []any{5.0, moved})
	c.close()
}

func TestSituations10To12Undo(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	a, b := c.does("human", draw(pt{0, 0})), c.does("human", draw(pt{9, 9}))
	c.does("human", undo(c.does("human", combine("char", Object{"letter": "x"}, a, b))))
	a2 := c.does("human", move(a, 1, 1))
	c.does("human", move(b, 2, 2))
	same(t, "each on its own", []float64{c.find(a).Dx, c.find(b).Dx}, []float64{1, 2})

	removed := c.does("human", remove(a2))
	c.does("human", undo(removed))
	c.does("ai", remove(a2))
	c.loses(act("human", c.given("human"), undo(removed)), "changed since")

	d := c.does("human", draw(pt{0, 0}))
	nudge := c.does("ai", move(d, 1, 0))
	c.loses(act("human", c.given("human"), undo(d)), "changed since", nudge)
	c.does("ai", undo(nudge))
	c.does("human", undo(d))
	c.close()
}

func TestSituation13MoveFollowsAMove(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	b := c.does("human", draw(pt{0, 0}))
	a := c.does("human", place(mark(pt{}), 10, 0, b))
	ai := c.given("ai")
	c.does("human", move(b, 500, 0))
	moved := c.lands(act("ai", ai, move(a, 12, 0)))
	_, items := c.state()
	same(t, "measured from b", where(items)[a], pt{512, 0})
	c.does("ai", move(moved, 12, 0, center))
	_, items = c.state()
	same(t, "the center by name", where(items)[a], pt{12, 0})
	c.close()
}

func TestSituation14CopyLeadsBack(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	a := c.does("human", draw(pt{0, 0}, pt{3, 7}))
	early := c.given("eve")
	ai := c.given("ai")
	c.does("human", remove(a)) // it may be gone by now
	copied := c.lands(act("ai", ai, copyOf(a, 50, 50)))
	same(t, "one mark", c.find(copied).Thing, nameOf(Object{"path": []pt{{0, 0}, {3, 7}}}))
	found := map[string]string{}
	c.makers(copied, found)
	who := map[string]bool{}
	for _, w := range found {
		who[w] = true
	}
	same(t, "both of you", who, map[string]bool{"human": true, "ai": true})
	c.loses(act("eve", early, copyOf(copied, 0, 0)), "in your frame", copied)
	c.loses(act("eve", c.given("eve"), copyOf(a, 0, 0)), "in your frame")
	c.loses(act("ai", ai, copyOf(a, 0, 0, a)), "no longer")
	c.close()
}

// Whoever lost is told what the thing they reached for was combined into.
func TestNowFollowsCombining(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	a, b := c.does("human", draw(pt{0, 0})), c.does("human", draw(pt{9, 9}))
	ai := c.given("ai")
	char := c.does("human", combine("char", Object{"letter": "x"}, a, b))
	word := c.does("human", combine("word", Object{"text": "x"}, char))
	moved := c.does("human", move(word, 1, 1))
	c.loses(act("ai", ai, place(mark(pt{}), 0, 30, a)), "no longer", moved)
	c.loses(act("ai", ai, move(a, 0, 30, b)), "no longer", moved)
	c.does("human", remove(moved))
	c.loses(act("ai", ai, remove(a)), "no longer")
	c.close()
}

func (c *child) find(name string) item {
	c.t.Helper()
	for _, i := range c.items() {
		if i.Item == name {
			return i
		}
	}
	c.t.Fatalf("no item %s", name)
	return item{}
}

func remaining(ink [][]pt, start pt) (out [][]pt) {
	for _, line := range ink {
		if line[0] != start {
			out = append(out, line)
		}
	}
	return out
}

func TestLosingRules(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	old := c.given("human")
	blind := c.given("human", "human")
	a := c.lands(act("human", old, draw(pt{0, 0})))
	// Not in its own frame, though it made it itself.
	c.loses(act("human", old, move(a, 1, 1)), "in your frame", a)
	c.loses(act("human", old, place(mark(pt{}), 1, 1, a)), "in your frame", a)
	c.loses(act("human", old, undo(a)), "in your frame", a)
	c.loses(act("human", blind, remove(a)), "in your frame", a)
	c.lands(act("human", blind, draw(pt{1, 1}))) // it reaches for nothing
	f := c.given("human")
	a2 := c.lands(act("human", f, move(a, 1, 1)))
	// It names the current one, and the thing was in its frame: nothing is lost.
	a3 := c.lands(act("human", f, move(a2, 2, 2)))
	b := c.does("human", draw(pt{5, 5}))
	c.loses(act("ai", c.given("ai"), combine("char", Object{"letter": "x"}, a, b)), "changed since", a3, b)
	c.does("human", remove(a3))
	c.loses(act("ai", c.given("ai"), combine("char", Object{"letter": "x"}, b, a3)), "", b)
	// A handle made to look like a version is not one.
	now, _ := c.state()
	fake := h(Object{"set": []any{Object{"item": 2}}}, now, c.get(now).Parts[1], b)
	c.loses(act("human", c.given("human"), h(Object{"op": "copy"}, fake)), "in your frame")
	c.loses(act("human", c.given("human"), h(Object{"op": "undo"}, fake)), "not a version")
	c.loses(act("human", c.given("human"), undo(nameOf("canvas"))), "nothing comes before")
	c.loses(act("human", c.given("human"), move(b, 0, 0, a)), "no", b)
	c.close()
}

func TestRequests(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	c := j.start("")
	c.refused(frameFor("human"), "not mounted")
	c.refused(ask("mount", Object{"name": "c", "app": "none"}), "")
	c.refused(ask("mount", Object{"name": "../c", "app": "canvas"}), "needs a name")
	c.mount("c", "canvas")
	c.mount("c", "canvas")
	first := c.do(frameFor("human"))
	same(t, "a frame is not flushed", first.Saved, false)
	f := first.handle()
	size := len(j.read())
	same(t, "the same frame", c.given("human"), f)
	same(t, "writes nothing", len(j.read()), size)
	q := act("human", f, draw(pt{1, 1}))
	landed := c.do(q)
	same(t, "landed", landed.Value["status"], any("landed"))
	same(t, "the act flushed its frame", c.do(frameFor("human")).handle() != f, true)
	lost := act("human", f, remove(landed.handle()))
	was := c.do(lost)
	c.does("ai", draw(pt{2, 2}))
	same(t, "a retry", c.do(q), landed)
	same(t, "a retry of a lost act", c.do(lost), was)

	mine := c.given("human")
	theirs := c.given("ai")
	size = len(j.read())
	c.refused(act("ai", mine, draw(pt{})), "not a frame")
	c.refused(act("eve", mine, draw(pt{})), "not a frame")
	c.refused(act("human", f[:60], draw(pt{})), "no handle")
	c.refused(act("human", landed.handle(), draw(pt{})), "not a frame")
	c.refused(by("ai", Object{"id": q["id"], "op": q["op"], "args": q["args"]}), "different request")
	c.refused(act("canvas", mine, draw(pt{})), "not an actor")
	c.refused(frameFor("canvas"), "not an actor")
	c.refused(frameFor("", "canvas"), "must name")
	c.refused(ask("frame", Object{"target": "c", "of": "canvas"}), "list")
	c.refused(ask("frame", Object{"target": "c", "of": []any{1}}), "nothing here")
	for _, gone := range []string{"dispatch", "hold", "undo", "view"} {
		c.refused(ask(gone, Object{"target": "c"}), "unknown operation")
	}
	c.refused(ask("read", Object{"target": "c", "handle": "h/no"}), "no handle")
	c.refused(ask("state", Object{"target": "c", "handle": mine}), "not a version")
	for _, output := range []any{
		nil, "x", 4, []any{}, Object{"value": 1}, Object{"parts": []any{}}, Object{"value": 1, "parts": nil},
		Object{"value": 1, "parts": []any{}, "handle": 1}, h(1, 4), h(1, "h/no"), h(1, h(2, h(3, "h/no"))),
		h("run", landed.handle()), h("work"), h(Object{"actor": "ai"}), h(Object{"frame": []string{}}), h(Object{"lost": "x"}),
		h(Object{"op": "place"}, h(Object{"core": "canvas", "app": "canvas", "version": 1})),
	} {
		c.refused(act("human", mine, output), "")
	}
	same(t, "the journal after refusals", len(j.read()), size)
	c.lands(act("ai", theirs, draw(pt{})))
	c.in.Write([]byte("nonsense\n"))

	// Text that JSON encoders disagree about.
	odd := "<&>\u2028\U0001F600\uffff\x7f\\\""
	strange := h(Object{"path": []pt{{math.Copysign(0, -1), 0}, {1e21, 5e-324}, {1e-7, -1e-7}}, odd: odd})
	c.does("human", place(strange, 0, 0))
	c.mount("d", "canvas") // a second one has its own state
	items := c.items()
	thing := items[len(items)-1].Thing
	c.refused(ask("read", Object{"target": "d", "handle": thing}), "no handle")
	live, _ := c.state()
	text := c.do(ask("read", Object{"target": "c", "handle": thing})).Value
	same(t, "odd text", text["value"].(map[string]any)[odd], any(odd))
	c.close()
	c = j.open()
	again, state := c.state()
	same(t, "after a restart", []any{again, state}, []any{live, items})
	same(t, "a retry after a restart", c.do(q), landed)
	same(t, "a lost one", c.do(lost), was)
	c.lands(act("human", mine, draw(pt{}))) // still given
	c.refused(act("ai", mine, draw(pt{})), "not a frame")
	j.start("").refuses("in use")
	c.close()
}

// What two actors are given is never the same frame, so a frame says whose it is.
func TestAFrameSaysWhoseItIs(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	c := j.open()
	c.given("ai")
	mine, theirs := c.given("human", "ai", "canvas"), c.given("ai", "ai", "canvas")
	same(t, "the rest", c.get(mine).Parts[1:], c.get(theirs).Parts[1:])
	c.refused(act("human", theirs, draw(pt{})), "not a frame")
	c.lands(act("human", mine, draw(pt{})))
	c.close()
	c = j.open()
	c.refused(act("human", theirs, draw(pt{})), "not a frame")
	c.lands(act("ai", theirs, draw(pt{})))
	c.close()
}

// Not a canvas: a list of whatever is sent. It misbehaves on request, by
// writing its own commit.
const rogue = `
const { writeSync } = require('fs')
module.exports = {
  *make({ parts: [before, act] }) {
    const { parts: [, , output] } = yield { read: act }
    const { value, parts } = yield { read: output }
    if (value === 'exit') process.exit()
    if (value.raw) writeSync(3, value.raw + '\n')
    if (value === 'nan') return { value: { x: 0 / 0 }, parts: [before] }
    if (value === 'stray') return { value: 1, parts: [act] }
    if (value === 'forge') return { value: 'run', parts: [before] }
    if (value === 'none') return
    if (value === 'refuse') return { refuse: 'no', now: [before, 'h/no'] }
    if (value === 'late') { yield { core: 'part', value: 'late', parts: [] }; throw Error('halfway') }
    if (value === 'deep') { yield { core: 'part', value: 'deep', parts: [] } }
    if (value === 'made') return { value: 'made', parts: [before, (yield { core: 'part', value: 1, parts: [{ value: 2, parts: [] }] }).handle] }
    return { value, parts: [before, ...parts] }
  },
  add: (state = [], made) => { if (made.value === 'bad') throw Error('cannot add'); if (made.value === 'inf') return [1 / 0]; return [...state, made.value] },
}`

func TestAnotherApplicationAndBrokenCommits(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	j.app(map[string]string{
		"rogue/app.json":      `{"name":"rogue","version":1,"root":"list"}`,
		"rogue/cores/list.js": rogue,
		"rogue/cores/part.js": `exports.make = function* (input) { if (input.value === 'deep') return { refuse: 'too deep' }; return { value: Object.keys(input).sort(), parts: input.parts } }`,
	})
	c := j.start("")
	c.mount("r", "rogue")
	frame := func() string { return c.do(ask("frame", Object{"target": "r"})).handle() }
	send := func(value any) Object {
		return ask("act", Object{"target": "r", "frame": frame(), "output": h(value)})
	}
	state := func() []any {
		r := c.do(ask("state", Object{"target": "r"}))
		return []any{r.Value["handle"], r.Value["state"]}
	}
	v := c.lands(send("good"))
	made := c.lands(send("made"))
	read := c.do(ask("read", Object{"target": "r", "handle": made}))
	same(t, "what a core made", read.Value["parts"].([]any)[1], any(nameOf([]string{"handle", "parts", "value"}, nameOf(2))))
	was := state()
	same(t, "a list", was, []any{made, []any{"list", "good", "made"}})
	for value, why := range map[string]string{
		"nan": "not JSON", "stray": "does not follow", "forge": "only the supervisor", "none": "value and parts", "refuse": "no",
		"late": "halfway", "deep": "too deep", "bad": "cannot add", "inf": "not JSON",
	} {
		r := c.do(send(value))
		if r.Value["status"] != "lost" || !strings.Contains(r.Value["why"].(string), why) {
			t.Fatalf("%s: %v", value, r.Value)
		}
	}
	// Nothing made on the way is kept.
	c.refused(ask("read", Object{"target": "r", "handle": nameOf([]string{"handle", "parts", "value"})}), "no handle")
	same(t, "after losing", state(), was)

	f := frame()
	size := len(j.read())
	free := string(encode(h("free")))
	commit := func(handles, names string) string {
		return `{"handles":[` + handles + `],"names":` + names + `,"value":{"status":"landed"}}`
	}
	after := func(parts ...any) (string, string) {
		return string(encode(h("next", parts...))), nameOf("next", parts...)
	}
	stray, strayName := after(v)
	bare, bareName := after()
	nextRoot, nextRootName := after(made)
	for name, line := range map[string]string{
		"which is not":      commit(string(encode(h("a", nameOf("free"))))+","+free, `{}`), // in the wrong order
		"to something not":  commit(free, `{"list":"h/no"}`),
		"does not follow":   commit(stray, `{"list":"`+strayName+`"}`),
		"not follow":        commit(bare, `{"human":"`+bareName+`"}`),
		"add to human":      commit(nextRoot, `{"list":"`+nextRootName+`"}`), // the actor's work is missing
		"not human's":       commit(bare, `{"stranger":"`+bareName+`"}`),
		"not a handle":      commit(`{"value":1}`, `{}`),
		"no reply":          `{"handles":[],"names":{}}`,
		"invalid character": `nonsense`,
	} {
		q := ask("act", Object{"target": "r", "frame": f, "output": h(Object{"raw": line})})
		c.refused(q, name)
	}
	c.refused(ask("act", Object{"target": "r", "frame": f, "output": h("exit")}), "exited")
	same(t, "the journal", len(j.read()), size)
	same(t, "the state", state(), was)
	c.lands(send("good"))
	c.close()

	for name, files := range map[string]map[string]string{
		"rootless": {"rootless/app.json": `{"name":"a","version":1,"root":"x"}`, "rootless/cores/list.js": rogue},
		"addless":  {"addless/app.json": `{"name":"a","version":1,"root":"x"}`, "addless/cores/x.js": `exports.make = function* () {}`},
	} {
		k := newJournal(t)
		k.app(files)
		d := k.start("")
		d.refused(ask("mount", Object{"name": "x", "app": name}), "root")
		d.close()
	}
}

func TestNewCoreIsOnlyAFile(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	c := j.open()
	a := c.does("human", draw(pt{1, 1}, pt{5, 5}))
	b := c.does("human", write("go", 30, 0))
	c.close()
	j.app(map[string]string{"canvas/cores/pair.js": `
exports.make = function* ({ value, parts }) { return { value: { at: value.at }, parts } }`})
	c = j.open()
	before := c.ink()
	c.does("human", combine("pair", Object{}, a, b)) // of a mark and a word
	nearly(t, "paired", c.ink(), before)
	c.does("human", place(h(Object{"arrow": true}, mark(pt{})), 3, 4)) // a new kind needs no core at all
	c.close()
}

func TestSyncCost(t *testing.T) {
	t.Parallel()
	base := newJournalWith(t, 1)
	run := func(make func(n int) any, n int) int {
		j := base.clone(t)
		path := filepath.Join(t.TempDir(), "stats")
		c := j.open("-stats", path)
		for k := range n {
			c.do(act("human", c.given("human"), make(k)))
		}
		c.close()
		raw, _ := os.ReadFile(path)
		var s struct{ Syncs, Flushed_bytes, Steps int }
		if json.Unmarshal(raw, &s) != nil || s.Flushed_bytes != len(j.read()) || s.Steps == 0 {
			t.Fatalf("%s for %d bytes", raw, len(j.read()))
		}
		return s.Syncs
	}
	for name, make := range map[string]func(int) any{
		"mark": func(int) any { return draw(pt{1, 1}) },
		"word": func(int) any { return write("hello", 0, 0) },
		"lost": func(int) any { return h(Object{"op": "jump"}) },
	} {
		if got := run(make, 6) - run(make, 1); got != 5 {
			t.Errorf("%s: 5 acts took %d syncs", name, got)
		}
	}
}

// Kill a copy of the same canvas at every step of a session, kill the reopening
// too, then check the third.
func TestKillAtEveryStep(t *testing.T) {
	base := newJournal(t)
	c := base.open()
	a := c.does("human", draw(pt{0, 0}, pt{0, 20}))
	b := c.does("human", draw(pt{10, 0}, pt{10, 20}))
	d := c.does("human", place(mark(pt{}), 5, 5, a))
	d2 := c.does("human", move(d, 6, 6, a))
	before, start := c.state()
	c.close()
	for name, output := range map[string]Object{
		"mark":    draw(pt{7, 7}, pt{8, 8}),
		"word":    write("hello", 0, 0),
		"combine": combine("char", Object{"letter": "n"}, a, b),
		"move":    move(b, 9, 9, a),
		"remove":  remove(a),
		"copy":    copyOf(a, 3, 3),
		"undo":    undo(d2),
		"lost":    move(d, 1, 1),
	} {
		for _, flags := range [][]string{nil, {"-lose-unflushed"}} {
			t.Run(name+strings.Join(flags, ""), func(t *testing.T) {
				t.Parallel()
				mount := ask("mount", Object{"name": "c", "app": "canvas"})
				frame := frameFor("human")
				c := base.clone(t).open()
				f := c.do(frame).handle()
				work := c.get(f).Parts[2]
				c.close()
				for n := 1; ; n++ {
					j, q := base.clone(t), act("human", f, output)
					var promised *reply
					session := func(at int) bool {
						c := j.start("", append([]string{"-crash-at", strconv.Itoa(at)}, flags...)...)
						if c.try(mount) != nil && c.try(frame) != nil {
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
						session(1 + n*7%24)
					}
					// Whole or absent, before anything is retried.
					c := j.open()
					now, state := c.state()
					next := c.given("human") // the same frame, if the act is absent
					absent := next == f
					if absent {
						same(t, "the state", []any{now, state}, []any{before, start})
						if promised != nil {
							t.Fatalf("step %d: a promised act is gone", n)
						}
					}
					r := c.do(q)
					if promised != nil {
						same(t, "a retry", r, promised)
					}
					if want := map[bool]string{true: "lost", false: "landed"}[name == "lost"]; r.Value["status"] != want || !r.Saved {
						t.Fatalf("step %d: %+v", n, r)
					}
					after, state2 := c.state()
					if !absent {
						same(t, "a retry's effect", []any{after, state2}, []any{now, state})
					}
					if name == "lost" {
						same(t, "after losing", after, before)
					} else {
						same(t, "the version", after, r.handle())
						same(t, "applied once", c.get(after).Parts[0], before)
					}
					done := c.get(c.get(c.given("human")).Parts[2])
					same(t, "the work", done.Parts, []string{work, r.handle()})
					c.close()
					same(t, "commits", bytes.Count(j.read(), []byte(fmt.Sprintf(`"id":"%s"`, q["id"]))), 1)
					if finished {
						if n < 24 {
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
			j := newJournal(t)
			f := nameOf(Object{"frame": []string{"canvas", "human"}}, nameOf(Object{"actor": "human"}), center, nameOf(Object{"actor": "human"}))
			q := act("human", f, draw(pt{1, 1}))
			c := j.start("", append([]string{"-crash-at", strconv.Itoa(n)}, flags...)...)
			if c.try(ask("mount", Object{"name": "c", "app": "canvas"})) != nil && c.try(frameFor("human")) != nil {
				c.try(q)
			}
			killed := c.killed()
			c = j.open()
			c.given("human")
			c.lands(q)
			same(t, "the marks", len(c.items()), 1)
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
			promised := map[int]*reply{}
			f := nameOf(Object{"frame": []string{"canvas", "human"}}, nameOf(Object{"actor": "human"}), center, nameOf(Object{"actor": "human"}))
			acts := []Object{act("human", f, draw(pt{1, 1})), act("human", f, draw(pt{2, 2}))}
			if c.try(ask("mount", Object{"name": "c", "app": "canvas"})) != nil && c.try(frameFor("human")) != nil {
				for i, q := range acts {
					if r := c.try(q); r != nil {
						promised[i] = r
					}
				}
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
			c.given("human")
			for i, q := range acts {
				if r := c.do(q); promised[i] != nil {
					same(t, "a retry", r, promised[i])
				}
			}
			same(t, "the marks", len(c.items()), 2)
			c.close()
		}
	}
}

func TestJournalDamage(t *testing.T) {
	t.Parallel()
	j := newJournal(t)
	c := j.open()
	f := c.given("human")
	c.lands(act("human", f, draw(pt{1, 1})))
	f = c.given("human")
	c.do(ask("flush", Object{}))
	whole := j.read()
	q := act("human", f, draw(pt{2, 2}))
	c.lands(q)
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
		same(t, "the marks", len(c.items()), 1)
		c.lands(q)
		same(t, "the marks", len(c.items()), 2)
		c.close()
		j.open().close() // what was kept is sound
	}
	for _, damaged := range [][]byte{flip(len(header)), flip(len(header) + 90), flip(last - 100), flip(last + 70), flip(flush - 1)} {
		os.WriteFile(j.path, damaged, 0o600)
		j.start("").refuses("corrupt")
		same(t, "the journal", bytes.Equal(j.read(), damaged), true)
	}
	os.WriteFile(j.path, []byte("someone's notes\n"), 0o600)
	j.start("").refuses("not a V8 journal")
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
	f := c.do(ask("frame", Object{"target": "s"})).handle()
	c.in.Write(append(encode(ask("act", Object{"target": "s", "frame": f, "output": h(1)})), '\n'))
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
