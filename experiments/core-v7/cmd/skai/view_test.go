package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func (c *child) view(who string, from ...string) (v View) {
	c.t.Helper()
	args := Object{"target": "c"}
	if from != nil {
		args["from"] = from[0]
	}
	r := c.do(by(who, ask("view", args)))
	if r.Value["status"] == "failed" {
		c.t.Fatal(r.Value)
	}
	if err := json.Unmarshal(encode(r.Value), &v); err != nil || v.Seen == nil {
		c.t.Fatal(r.Value, err)
	}
	return v
}

func (v View) find(t testing.TB, handle string) Seen {
	t.Helper()
	i := slices.IndexFunc(v.Seen, func(s Seen) bool { return s.Handle == handle })
	if i < 0 {
		t.Fatalf("%s is not seen", handle)
	}
	return v.Seen[i]
}

func (v View) sees(handle string) bool {
	return slices.ContainsFunc(v.Seen, func(s Seen) bool { return s.Handle == handle })
}

func exact(t testing.TB, what string, got Seen, time int, mass float64) {
	t.Helper()
	if got.Time != time || math.Abs(got.Mass-mass) > 1e-9 {
		t.Fatalf("%s: got time %d and mass %v, want %d and %v", what, got.Time, got.Mass, time, mass)
	}
}

// note places something new, by itself or from another item.
func (c *child) note(who string, from ...string) string {
	c.t.Helper()
	var place any
	if from != nil {
		place = at(from[0], 5, 5, 1)
	}
	return c.ok(by(who, put("mark", Object{"path": []pt{{0, 0}, {3, 4}}}, place))).handle()
}

func TestSituations(t *testing.T) {
	t.Parallel()
	t.Run("1 what you just made or picked up is heavier", func(t *testing.T) {
		c := newJournal(t).open()
		a, b := c.note("human"), c.note("human")
		v := c.view("human")
		exact(t, "the new one", v.find(t, b), 1, 1)
		exact(t, "the old one", v.find(t, a), 2, 0.5)
		same(t, "heaviest first", v.Seen[0].Handle, b)
		c.ok(hold(a))
		v = c.view("human")
		if v.find(t, a).Mass <= v.find(t, b).Mass {
			t.Fatal(v)
		}
		c.close()
	})
	t.Run("3 picking an old note up again", func(t *testing.T) {
		c := newJournal(t).open()
		old := c.note("human")
		for range 5 {
			c.note("human")
		}
		before := c.view("human").find(t, old)
		c.ok(hold(old))
		after := c.view("human").find(t, old)
		if after.Time >= before.Time || after.Mass <= before.Mass {
			t.Fatal(before, after)
		}
		c.close()
	})
	t.Run("4 the AI makes fifty things of its own", func(t *testing.T) {
		c := newJournal(t).open()
		first := c.note("human")
		c.note("human", first)
		before := c.view("human")
		last := ""
		for i := range 50 {
			if last == "" || i%3 == 0 {
				last = c.note("ai")
			} else {
				last = c.note("ai", last)
			}
		}
		same(t, "what the human sees", c.view("human"), before)
		same(t, "what the AI sees", len(c.view("ai").Seen), 50)
		c.close()
	})
	t.Run("5 the AI answers a question it holds", func(t *testing.T) {
		c := newJournal(t).open()
		own := c.note("ai")
		c.note("ai")
		question := c.note("human")
		c.ok(by("ai", hold(question)))
		answer := c.note("ai")
		v := c.view("human")
		exact(t, "the answer", v.find(t, answer), 4, 0.25)
		if v.find(t, own).Time <= 4 {
			t.Fatal(v)
		}
		c.close()
	})
	t.Run("6 shared letters do not relate notes", func(t *testing.T) {
		c := newJournal(t).open()
		a := c.ok(put("word", Object{"text": "hello"}, nil)).handle()
		b := c.ok(by("ai", put("word", Object{"text": "hello"}, nil))).handle()
		same(t, "they are one word", c.items().Items[0].Thing, c.items().Items[1].Thing)
		if c.view("human").sees(b) || c.view("ai").sees(a) || c.view("human", a).sees(b) {
			t.Fatal("they are related")
		}
		c.close()
	})
}

// These are the rule's own answers, not faults in the code: the slow version
// below gives the same ones. The first two contradict the spec's situations. They
// are here so that a better rule shows up as a failure. SEAMS.md explains each.
func TestWhereTheRuleIsWrong(t *testing.T) {
	t.Parallel()
	t.Run("situation 2: a hub loses to the newest note", func(t *testing.T) {
		c := newJournal(t).open()
		hub := c.note("human")
		for range 10 {
			c.note("human", hub)
		}
		heavier := 0 // for how many unrelated notes the hub stays heavier
		var notes []string
		for n := 1; n <= 9; n++ {
			notes = append(notes, c.note("human"))
			if v := c.view("human"); v.find(t, hub).Mass > v.find(t, notes[n-1]).Mass {
				heavier = n
			}
		}
		same(t, "notes until the hub is lighter", heavier, 7)
		v := c.view("human")
		exact(t, "the hub", v.find(t, hub), 11, 1./11+1./12+9./13)
		exact(t, "the newest", v.find(t, notes[8]), 1, 1)
		exact(t, "the middle one", v.find(t, notes[4]), 5, 1./5) // lighter than both, as it should be
		c.close()
	})
	t.Run("situation 5: the answer ties with an unrelated note", func(t *testing.T) {
		c := newJournal(t).open()
		own := c.note("ai")
		question := c.note("human")
		c.ok(by("ai", hold(question)))
		answer := c.note("ai")
		v := c.view("human")
		exact(t, "the answer", v.find(t, answer), 4, 0.25)
		exact(t, "the unrelated note", v.find(t, own), 4, 0.25)
		c.close()
	})
	t.Run("situation 3: picking a hub up makes it lighter", func(t *testing.T) {
		c := newJournal(t).open()
		hub := c.note("human")
		var from []string
		for range 7 {
			from = append(from, c.note("human", hub))
		}
		c.ok(hold(from...))
		before := c.view("human").find(t, hub)
		c.ok(hold(hub))
		after := c.view("human").find(t, hub)
		t.Log(before, after)
		if after.Time >= before.Time || after.Mass >= before.Mass {
			t.Fatal(before, after)
		}
		c.close()
	})
	t.Run("situations 4 and 6: two observers share a revision", func(t *testing.T) {
		c := newJournal(t).open()
		c.ok(hold())
		c.ok(by("ai", hold()))
		human, _ := c.state("human")
		ai, _ := c.state("ai")
		same(t, "one handle", ai, human)
		a := c.note("human")
		before := len(c.view("human").Seen)
		b := c.note("ai")
		same(t, "what the human sees", len(c.view("human").Seen), before+1)
		same(t, "related", c.view("human", a).sees(b), true)
		c.close()
	})
	t.Run("situation 4: undoing its own work relates the AI to the human", func(t *testing.T) {
		c := newJournal(t).open()
		a := c.note("human")
		before := c.view("human").find(t, a)
		c.note("ai")
		c.ok(by("ai", undo()))
		exact(t, "before", before, 1, 1)
		exact(t, "after", c.view("human").find(t, a), 1, 1+1./3)
		c.close()
	})
	t.Run("a removed note is heavier than one still there", func(t *testing.T) {
		c := newJournal(t).open()
		gone, there := c.note("human"), c.note("human")
		c.ok(remove(gone))
		v := c.view("human")
		exact(t, "the removed one", v.find(t, gone), 2, 1./2+1./3)
		exact(t, "the one still there", v.find(t, there), 2, 1./2)
		same(t, "heaviest is the removal itself", v.Seen[0].Handle != gone, true)
		c.close()
	})
	t.Run("holding one thing again and again makes it heavier", func(t *testing.T) {
		c := newJournal(t).open()
		a := c.note("human")
		for range 9 {
			c.ok(hold(a))
		}
		exact(t, "the note", c.view("human").find(t, a), 1, 1+1./2+8./3)
		c.close()
	})
}

func TestViewArguments(t *testing.T) {
	t.Parallel()
	c := newJournal(t).open()
	nobody := View{Seen: []Seen{}}
	same(t, "an observer that never was", c.view("human"), nobody)
	a := c.note("human")
	same(t, "another one", c.view("ai"), nobody)
	now, _ := c.state("human")
	same(t, "from", *c.view("human").From, now)
	same(t, "from left out", c.view("ai", now.(string)), c.view("human"))
	thing := c.get(a).Definition.Dependencies[0]
	input := c.get(a).Definition.Dependencies[1]
	exact(t, "from an input", c.view("human", input).find(t, a), 1, 1./3)
	exact(t, "from the root", c.view("human", a).find(t, a), 0, 1./2)
	gone := c.note("human")
	c.ok(undo())
	for _, from := range []any{thing, gone, "h/no", "", 4} {
		c.refused(ask("view", Object{"target": "c", "from": from}), "from")
	}
	c.refused(by("canvas", ask("view", Object{"target": "c"})), "not an observer")
	c.refused(ask("view", Object{"target": "d"}), "not mounted")
	same(t, "what was undone", c.view("human").sees(gone), false)
	c.ok(undo())
	same(t, "an empty canvas", len(c.view("human").Seen), 0)
	c.close()
}

// slowView is the spec's wording, one sentence at a time, over the journal's text.
// live is the root's revisions, which this test keeps count of by itself.
type slowView struct {
	names   []string
	made    map[string]map[string]any
	live    []string
	between [][]bool
}

func slowly(t testing.TB, j journal, live []string) *slowView {
	s := &slowView{made: map[string]map[string]any{}, live: live}
	for _, line := range bytes.Split(j.read(), []byte("\n"))[1:] {
		if len(line) == 0 {
			continue
		}
		var record struct{ Handles []Raw }
		if err := json.Unmarshal(line[65:], &record); err != nil {
			t.Fatal(err)
		}
		for _, raw := range record.Handles {
			var made struct{ Definition map[string]any }
			json.Unmarshal(raw, &made)
			h, _ := parse(raw)
			_, revision := made.Definition["previous"]
			producer := made.Definition["producer"]
			if producer == "input@1" || producer == "observer@1" || revision && slices.Contains(live, h.name) {
				if s.made[h.name] == nil {
					s.names = append(s.names, h.name)
				}
				s.made[h.name] = made.Definition
			}
		}
	}
	for _, a := range s.names {
		row := make([]bool, len(s.names))
		for i, b := range s.names {
			row[i] = s.refers(a, b) || s.refers(b, a) || s.came(a, b) || s.came(b, a)
		}
		s.between = append(s.between, row)
	}
	return s
}

func (s *slowView) refers(a, to string) bool {
	return slices.Contains(s.made[a]["dependencies"].([]any), any(to))
}

func (s *slowView) came(before, after string) bool {
	return s.made[after]["producer"] == "observer@1" && s.made[after]["previous"] == any(before)
}

func (s *slowView) view(from string) View {
	const never = math.MaxInt32
	times := make([]int, len(s.names))
	for i, name := range s.names {
		if times[i] = never; name == from {
			times[i] = 0
		}
	}
	for changed := true; changed; {
		changed = false
		for i := range s.names {
			for k := range s.names {
				if s.between[i][k] && times[k] != never && times[k]+1 < times[i] {
					times[i], changed = times[k]+1, true
				}
			}
		}
	}
	v := View{From: &from, Seen: []Seen{}}
	for i, name := range s.names {
		if times[i] == never || !slices.Contains(s.live, name) {
			continue
		}
		seen := Seen{Handle: name, Time: times[i]}
		for k, other := range s.names {
			if times[k] != never && s.refers(other, name) {
				seen.Mass += 1 / (1 + float64(times[k]))
			}
		}
		v.Seen = append(v.Seen, seen)
	}
	return v
}

// agree compares two views. Masses may differ in the last digits, because they
// are added up in another order.
func agree(t testing.TB, got, want View) {
	t.Helper()
	same(t, "from", got.From, want.From)
	for i := range got.Seen {
		if i > 0 {
			a, b := got.Seen[i-1], got.Seen[i]
			if cmp.Or(cmp.Compare(b.Mass, a.Mass), cmp.Compare(a.Time, b.Time), cmp.Compare(a.Handle, b.Handle)) >= 0 {
				t.Fatalf("%v is before %v", a, b)
			}
		}
	}
	index := func(v View) map[string]string {
		m := map[string]string{}
		for _, s := range v.Seen {
			m[s.Handle] = fmt.Sprintf("time %d mass %.9f", s.Time, s.Mass)
		}
		return m
	}
	same(t, "seen", index(got), index(want))
}

func TestAgainstASlowVersion(t *testing.T) {
	t.Parallel()
	for seed := range int64(8) {
		j, r := newJournal(t), rand.New(rand.NewSource(seed))
		c := j.start("nosync")
		c.mount("c", "canvas")
		var live, all []string
		who := []string{"human", "ai", "other"}
		counts := map[string]int{}
		for step := range 70 {
			name := who[r.Intn(3)]
			items := c.items().Items
			pick := func() string { return items[r.Intn(len(items))].Item }
			var from any
			if len(items) > 0 && r.Intn(3) == 0 {
				from = pick()
			}
			var q Object
			kind := []string{"place", "place", "word", "move", "remove", "combine", "undo", "hold", "hold"}[r.Intn(9)]
			switch {
			case kind == "hold":
				var some []string
				for range r.Intn(4) {
					if len(all) > 0 { // repeats and undone revisions included
						some = append(some, all[r.Intn(len(all))])
					}
				}
				q = hold(some...)
			case kind == "undo":
				q = undo()
			case kind == "word":
				q = put("word", Object{"text": "ab"}, at(from, 1, 2, 1))
			case kind == "place" || len(items) < 3:
				q = put("mark", Object{"path": []pt{{0, 0}, {1, 2}}}, at(from, 3, 4, 1))
			case kind == "move":
				q = move(pick(), at(from, 1, 1, 1))
			case kind == "remove":
				q = remove(pick())
			case kind == "combine":
				q = put("char", Object{"letter": "x"}, nil, pick(), pick())
			}
			reply := c.do(by(name, q))
			if reply.Value["status"] != "ok" {
				continue
			}
			counts[kind]++
			switch q["op"] {
			case "undo":
				live = live[:len(live)-1]
			case "dispatch":
				live = append(slices.Clone(live), reply.handle())
				all = append(all, reply.handle())
			}
			if step%10 != 9 {
				continue
			}
			slow, size := slowly(t, j, live), len(j.read())
			for _, name := range who {
				if now, _ := c.state(name); now != nil {
					agree(t, c.view(name), slow.view(now.(string)))
				}
			}
			same(t, "the journal after viewing", len(j.read()), size)
		}
		slow := slowly(t, j, live)
		for _, from := range slow.names {
			agree(t, c.view("human", from), slow.view(from))
		}
		live2 := c.view("human")
		c.close()
		c = j.open()
		same(t, "after a restart", c.view("human"), live2)
		c.close()
		t.Log(len(slow.names), "walked", counts)
	}
}

// The same session with views, without views, and with the projection's file
// deleted: every other reply and every journal byte is the same.
func TestTheProjectionCanBeRemoved(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	files, _ := filepath.Glob("*")
	for _, name := range append(files, "../../go.mod") {
		if name == "view.go" || filepath.Ext(name) == ".go" && len(name) > 8 && name[len(name)-8:] == "_test.go" {
			continue
		}
		text, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(dir, filepath.Base(name)), text, 0o644)
	}
	bin := filepath.Join(dir, "skai-without")
	build := exec.Command("go", "build", "-o", bin, ".")
	build.Dir = dir
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}

	a := draw(pt{1, 1}, pt{9, 9})
	var item string
	script := []func() Object{
		func() Object { return a },
		func() Object { return by("ai", hold(item)) },
		func() Object { return by("ai", put("word", Object{"text": "yes"}, at(item, 5, 5, 1))) },
		func() Object { return move(item, at(nil, 3, 3, 1)) },
		func() Object { return by("ai", undo()) },
		func() Object { return remove(item) },
		func() Object { return ask("state", Object{"target": "c"}) },
		func() Object { return by("ai", ask("state", Object{"target": "c", "name": "ai"})) },
	}
	mount := ask("mount", Object{"name": "c", "app": "canvas"})
	var requests []Object
	run := func(views bool, program string) (replies []*reply, bytes string) {
		j := newJournal(t)
		c := j.startProgram(program, "")
		c.do(mount)
		for i, make := range script {
			if len(requests) == i {
				requests = append(requests, make()) // ids are random, so make each once
			}
			replies = append(replies, c.do(requests[i]))
			item = replies[0].handle()
			if views {
				for _, who := range []string{"human", "ai", "nobody"} {
					same(t, "views", c.view(who), c.view(who))
				}
			} else if program == bin {
				c.refused(ask("view", Object{"target": "c"}), "unknown operation")
			}
		}
		c.close()
		return replies, string(j.read())
	}
	viewed, viewedBytes := run(true, os.Args[0])
	plain, plainBytes := run(false, os.Args[0])
	without, withoutBytes := run(false, bin)
	same(t, "replies without views", plain, viewed)
	same(t, "replies without the projection", without, viewed)
	if viewedBytes != plainBytes || viewedBytes != withoutBytes {
		t.Fatal("the journals differ")
	}
}

func TestTwoThousandItems(t *testing.T) {
	j := newJournal(t)
	c := j.start("nosync")
	c.mount("c", "canvas")
	r := rand.New(rand.NewSource(1))
	var items []string
	for i := range 2000 {
		who := "human"
		if i%4 == 3 {
			who = "ai"
			if i%40 == 3 {
				c.ok(by("ai", hold(items[i-1])))
			}
		}
		if i%2 == 0 && i > 0 {
			items = append(items, c.note(who, items[r.Intn(i)]))
		} else {
			items = append(items, c.ok(by(who, put("word", Object{"text": "note"}, nil))).handle())
		}
	}
	var took []time.Duration
	for range 21 {
		start := time.Now()
		c.in.Write(append(encode(ask("view", Object{"target": "c"})), '\n'))
		line, err := c.out.ReadBytes('\n')
		took = append(took, time.Since(start))
		if err != nil || bytes.Count(line, []byte(`"time"`)) != 2000 {
			t.Fatal(err, len(line))
		}
	}
	first := took[0]
	slices.Sort(took)
	t.Logf("first %v, median %v, slowest %v", first, took[10], took[20])
	if took[10] > 100*time.Millisecond {
		t.Error("too slow")
	}
	c.close()
}

// Two histories record exactly the same handles, but a different note is undone
// in each. So the handles alone do not say what has been undone.
func TestUndoneIsNotInTheHandles(t *testing.T) {
	t.Parallel()
	first := draw(pt{0, 0})
	mine, theirs := by("human", draw(pt{1, 1})), by("ai", draw(pt{2, 2}))
	undone := by("other", undo())
	run := func(script ...Object) (handles []string, current any, seen int) {
		j := newJournal(t)
		c := j.open()
		var last *reply
		for _, q := range script {
			last = c.ok(q)
		}
		current, _ = c.state("")
		same(t, "the current revision", current, any(last.handle()))
		seen = len(c.view("human").Seen)
		c.close()
		_, records, err := openJournal(j.path, &Steps{})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range records {
			if r.Commit != nil {
				for _, raw := range r.Handles {
					handles = append(handles, string(raw))
				}
			}
		}
		slices.Sort(handles)
		return handles, current, seen
	}
	a, nowA, seenA := run(first, mine, undone, theirs)
	b, nowB, seenB := run(first, theirs, undone, mine)
	same(t, "the handles", a, b)
	if nowA == nowB || seenA == seenB {
		t.Fatal("the histories do not differ", seenA, seenB)
	}
}
