package main

import (
	"fmt"
	"math/rand"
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
func (s *slow) act(n int, by string, value object, parts []string, why string) string {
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

func (s *slow) places() [][2]string {
	out := [][2]string{}
	for _, p := range s.filled {
		if h := s.now()[p].thing; h != "" {
			out = append(out, [2]string{p, h})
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
			w := newWorld(t, name)
			w.fail = "nosync:"
			w.start()
			random(t, w, rand.New(rand.NewSource(seed)), 400)
		})
	}
}

func random(t *testing.T, w *world, r *rand.Rand, acts int) {
	s := &slow{states: []map[string]slot{{}}, acts: map[int]slowAct{}}
	actors := []string{"human", "ai", "third"}
	frames := map[string][]view{}
	ends := map[string]int{}
	last := 0
	for i := range acts {
		by := actors[r.Intn(3)]
		if frames[by] == nil || r.Intn(3) == 0 {
			v := w.look(by)
			same(t, "places", v.Places, s.places())
			same(t, "mine", v.Mine, s.mine(by))
			frames[by] = append(frames[by], v)
		}
		// Mostly from the latest frame, sometimes from an old one.
		f := frames[by][len(frames[by])-1]
		if r.Intn(4) == 0 {
			f = frames[by][r.Intn(len(frames[by]))]
		}
		var value object
		var parts []string
		some := func(n int) []string {
			places := []string{}
			for _, k := range r.Perm(len(f.Places))[:min(n, len(f.Places))] {
				places = append(places, f.Places[k][0])
				parts = append(parts, f.Places[k][1])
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
		default:
			value = undo(r.Intn(last + 2))
		}
		got := w.act(by, f.State, value, parts...)
		why, _ := got.Done["lost"].(string)
		want := s.act(got.Act, by, value, parts, why)
		if _, ok := got.Done[want]; !ok {
			t.Fatalf("act %d, %v by %s: want it %s, got %+v", i, value, by, want, got)
		}
		ends[want]++
		last = got.Act
		if i%97 == 96 {
			w.restart()
		}
	}
	before := w.look("human")
	same(t, "places", before.Places, s.places())
	w.restart()
	same(t, "after a restart", w.look("human"), before)
	w.stop()
	w.verifies()
	for _, end := range []string{"landed", "erased", "undone", "lost", "refused"} {
		if ends[end] < 5 {
			t.Fatalf("this tried too little: %v", ends)
		}
	}
}
