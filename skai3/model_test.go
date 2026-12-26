package main

import (
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// slow is the canvas's rules written a second time: every state in full, and nothing shared
// with the supervisor or the core but the hash.
type slow struct {
	states []map[string]slot
	acts   map[int]slowAct // those that made a state
	filled []string
}

type slot struct {
	thing string
	act   int
}

type slowAct struct {
	by       string
	was, now map[string]slot // what it put
}

func (s *slow) now() map[string]slot { return s.states[len(s.states)-1] }

func (s *slow) put(n int, by string, puts map[string]slot) {
	next := map[string]slot{}
	for p, h := range s.now() {
		next[p] = h
	}
	a := slowAct{by, map[string]slot{}, map[string]slot{}}
	var order []string
	for p := range puts {
		order = append(order, p)
	}
	slices.Sort(order)
	for _, p := range order {
		a.was[p], a.now[p] = next[p], puts[p]
		next[p] = puts[p]
		if puts[p].thing != "" && !slices.Contains(s.filled, p) {
			s.filled = append(s.filled, p)
		}
	}
	s.acts[n] = a
	s.states = append(s.states, next)
}

// act does what act n by somebody should do, and says how it should end. Why something is
// lost is not a rule, so that is told.
func (s *slow) act(n int, by string, scene map[string]slot, value object, parts []string, why string) string {
	me := nameOf(value, parts...)
	lose := func(places []string) string {
		inside := []string{me}
		for _, p := range places {
			if h := s.now()[p].thing; h != "" && !slices.Contains(inside, h) {
				inside = append(inside, h)
			}
		}
		s.put(n, by, map[string]slot{fmt.Sprintf("lost/#%d", n): {nameOf(object{"lost": why, "by": by}, inside...), n}})
		return "lost"
	}
	if _, ok := value["points"]; ok {
		s.put(n, by, map[string]slot{at(n): {me, n}})
		return "landed"
	}
	if k, ok := value["undo"].(int); ok {
		a, ok := s.acts[k]
		if !ok || a.by != by {
			return "refused"
		}
		var places []string
		same := true
		for p, h := range a.now {
			places = append(places, p)
			same = same && s.now()[p] == h
		}
		if slices.Sort(places); !same {
			return lose(places)
		}
		s.put(n, by, a.was)
		return "undone"
	}
	places, combine := value["combine"].([]string)
	if !combine {
		places = value["erase"].([]string)
	}
	seen := map[string]bool{}
	for _, p := range places {
		if seen[p] || strings.HasPrefix(p, "lost/") {
			return "refused"
		}
		seen[p] = true
	}
	if len(places) == 0 || len(places) != len(parts) {
		return "refused"
	}
	for i, p := range places {
		if scene[p].thing != parts[i] {
			return "refused"
		}
	}
	puts := map[string]slot{}
	for i, p := range places {
		if s.now()[p].thing != parts[i] {
			return lose(places)
		}
		puts[p] = slot{"", n}
	}
	if !combine {
		s.put(n, by, puts)
		return "erased"
	}
	puts[at(n)] = slot{nameOf(object{"as": value["as"], "of": places}, parts...), n}
	s.put(n, by, puts)
	return "landed"
}

func (s *slow) places() []placed {
	out := []placed{}
	for rank, p := range s.filled {
		if h := s.now()[p].thing; h != "" {
			out = append(out, placed{p, h, rank})
		}
	}
	return out
}

func (s *slow) mine(by string) []int {
	out := []int{}
	for n, a := range s.acts {
		if a.by == by {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

func TestS18RandomActs(t *testing.T) {
	for seed := range int64(6) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			t.Parallel()
			name := ""
			if seed == 0 {
				name = "s18-random-acts"
			}
			w := newWorld(t, name, "-grants", grantsFile(t, editors()...))
			w.fail = "nosync:"
			w.start()
			random(t, w, rand.New(rand.NewSource(seed)), 400, nil)
		})
	}
}

// random has three actors act, and checks every answer and every look against the slow
// version. It restarts now and then, unless something else is to follow each act.
func random(t *testing.T, w *world, r *rand.Rand, acts int, each func(i int, got result)) {
	quiet := w.quiet
	w.quiet = true
	s := &slow{states: []map[string]slot{{}}, acts: map[int]slowAct{}}
	actors := []string{"human", "ai", "third"}
	views := map[string][]view{}
	scenes := map[string]map[string]slot{} // what was shown, by state
	ends := map[string]int{}
	last, step, differ := 0, 0, list{}
	report := func() {
		w.quiet = quiet
		w.wrote("random acts, against the slow version", object{"test": t.Name(), "acts": acts}, object{"steps where they differ": differ, "ends": ends})
	}
	agree := func(what string, got, slow any) {
		t.Helper()
		if !reflect.DeepEqual(got, slow) {
			differ = append(differ, object{"step": step, "of": what, "skai3": fmt.Sprint(got), "slow": fmt.Sprint(slow)})
			report()
			t.Fatal(differ)
		}
	}
	for i := range acts {
		step = i
		by := actors[r.Intn(3)]
		if views[by] == nil || r.Intn(3) == 0 {
			v := w.look(by)
			agree("places", v.Places, s.places())
			agree("mine", v.Mine, s.mine(by))
			views[by] = append(views[by], v)
			scenes[v.State] = s.now()
		}
		// Mostly from the latest view, sometimes from an old one.
		f := views[by][len(views[by])-1]
		if r.Intn(4) == 0 {
			f = views[by][r.Intn(len(views[by]))]
		}
		var value object
		var parts []string
		some := func(n int) []string {
			places := []string{}
			for _, k := range r.Perm(len(f.Places))[:min(n, len(f.Places))] {
				places = append(places, f.Places[k].place)
				parts = append(parts, f.Places[k].handle)
			}
			return places
		}
		switch k := r.Intn(12); {
		case k < 4:
			value = stroke(0, 0, float64(r.Intn(3)), 1) // often equal to another
		case k < 6:
			value = object{"erase": some(1 + r.Intn(3))}
		case k < 8:
			value = object{"combine": some(1 + r.Intn(3)), "as": float64(r.Intn(2))}
		case k < 11 && len(s.mine(by)) > 0:
			mine := s.mine(by)
			value = undo(mine[max(0, len(mine)-1-r.Intn(6))])
		case k == 11 && i%2 == 0 && len(s.filled) > 0: // named whether it was seen or not
			p := s.filled[r.Intn(len(s.filled))]
			value, parts = object{"erase": []string{p}}, []string{nameOf(stroke(0, 0, float64(r.Intn(3)), 1))}
		default:
			value = undo(r.Intn(last + 2))
		}
		w.session(by)
		got := w.act(by, f, value, parts...)
		why, _ := got.Done["lost"].(string)
		want := s.act(got.Act, by, scenes[f.State], value, parts, why)
		end := got.Failed
		for key := range got.Done {
			end = key
		}
		agree(fmt.Sprintf("how %v by %s ends", value, by), end, want)
		ends[want]++
		last = got.Act
		if each != nil {
			each(i, got)
		} else if i%97 == 96 {
			w.restart()
		}
	}
	if each != nil {
		report()
		return
	}
	before := w.look("human")
	agree("places at the end", before.Places, s.places())
	w.restart()
	agree("a view after a restart", w.look("human").shows(), before.shows())
	report()
	w.stop()
	w.verifies()
	for _, end := range []string{"landed", "erased", "undone", "lost", "refused"} {
		if ends[end] < 5 {
			t.Fatalf("this tried too little: %v", ends)
		}
	}
}
