package main

import (
	"fmt"
	"math/rand"
	"reflect"
	"slices"
	"testing"
)

// sheet is what a page has after the views it applied, kept in the simplest way.
type sheet struct {
	view    view
	places  map[string]placed
	mine    []int
	handles map[string]content
}

func (s *sheet) apply(t testing.TB, v view) {
	t.Helper()
	if v.Base == nil {
		*s = sheet{places: map[string]placed{}, handles: map[string]content{}}
	} else if *v.Base != s.view.View {
		t.Fatalf("view %d continues %d, and the page has %d", v.View, *v.Base, s.view.View)
	}
	for _, p := range v.Places {
		if p.handle == "" {
			if v.Base == nil || s.places[p.place].handle == "" {
				t.Fatalf("view %d says that %s is empty, which it was", v.View, p.place)
			}
			delete(s.places, p.place)
			continue
		}
		if s.places[p.place].handle == p.handle {
			t.Fatalf("view %d says of %s what was so", v.View, p.place)
		}
		s.places[p.place] = p
	}
	for name, h := range v.Handles {
		s.handles[name] = h
	}
	s.mine = append(s.mine, v.Mine...)
	s.view = v
}

// differs says where this is not what a full look at the same state has.
func (s *sheet) differs(full view) list {
	out := list{}
	compare := func(what string, got, want any) {
		if !reflect.DeepEqual(got, want) {
			out = append(out, object{"view": s.view.View, "of": what, "the page": fmt.Sprint(got), "a full look": fmt.Sprint(want)})
		}
	}
	places := []placed{}
	for _, p := range s.places {
		places = append(places, p)
	}
	slices.SortFunc(places, func(a, b placed) int { return a.rank - b.rank })
	compare("the state", s.view.State, full.State)
	compare("places and ranks", places, append([]placed{}, full.Places...))
	compare("mine", append([]int{}, s.mine...), append([]int{}, full.Mine...))
	for name, h := range full.Handles {
		compare("handle "+name, s.handles[name], h)
	}
	return out
}

func (p *peer) follows(core string) view {
	p.t.Helper()
	return p.looks(object{"session": p.session(), "core": core, "follow": true})
}

// shown is the next view that comes without being asked for.
func (p *peer) shown() view {
	p.t.Helper()
	for len(p.views) == 0 {
		a := p.line()
		if a == nil {
			p.t.Fatalf("no view came: %s", p.world.stderr)
		}
		if id, is := a["id"].(string); is {
			p.early[id] = a
			continue
		}
		p.unasked(a)
	}
	v := p.views[0]
	p.views = p.views[1:]
	return v
}

func TestS24TenStrokesOneView(t *testing.T) {
	w := withStudio(t, "s24-ten-strokes-one-view")
	p := w.studio()
	from := p.looksAt("canvas") // what the strokes are drawn on
	v := p.follows("canvas")
	same(t, "a full look", v.Base, (*int)(nil))
	views := func() (n int) {
		for _, c := range logOf(t, w.data()).crossings {
			if c.F == look.Name && c.X != "" && logOf(t, w.data()).views[c.N].follow {
				n++
			}
		}
		return n
	}
	before := p.stats()
	drawn := []string{}
	for i := range 10 {
		r := p.act("human", from, stroke(1, 1, 2, float64(i)))
		drawn = append(drawn, at(r.Act))
	}
	after := p.stats()
	same(t, "ten syncs", after["syncs"].(float64)-before["syncs"].(float64), 10.0)
	same(t, "one view", []int{views(), len(p.views)}, []int{1, 0})
	p.reports(v)
	patch := p.shown()
	same(t, "all ten", []any{*patch.Base, patch.names(), len(patch.Mine)}, []any{v.View, drawn, 10})
	last := p.stats()
	same(t, "one sync more", last["syncs"].(float64)-after["syncs"].(float64), 1.0)
	same(t, "one view more", []int{views(), len(p.views)}, []int{2, 0})
	p.reports(patch) // it has what there is
	same(t, "nothing more", p.stats(), last)
	p.do(object{"op": "close"})
	p.raw("!exit 0")
	w.ends()
	w.verifies()
}

func TestS27OnePageFollows(t *testing.T) {
	for seed := range int64(4) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			w := withStudioNotStarted(t, fmt.Sprintf("s27-one-page-follows-%d", seed), "-grants", grantsFile(t, editors()...))
			w.fail = "nosync:"
			w.start()
			w.quiet = true
			p := w.studio()
			var s sheet
			s.apply(t, p.follows("canvas"))
			r := rand.New(rand.NewSource(seed + 100))
			reported, views, compared, differences := false, 1, 0, list{}
			full := func() {
				t.Helper()
				compared++
				differences = append(differences, s.differs(p.looks(object{"session": p.session(), "core": "canvas", "state": s.view.State}))...)
			}
			const acts = 250
			random(t, w, rand.New(rand.NewSource(seed)), acts, func(i int, got result) {
				if reported && got.State != "" {
					s.apply(t, p.shown())
					same(t, "it is of the state that was made", s.view.State, got.State)
					reported = false
					views++
					full()
				}
				if !reported && r.Intn(4) == 0 {
					p.reports(s.view)
					reported = true
					if now := w.look("human").State; now != s.view.State {
						s.apply(t, p.shown())
						same(t, "it is of the present state", s.view.State, now)
						reported = false
						views++
						full()
					}
				}
			})
			same(t, "no view came that was not due", len(p.views), 0)
			if views < 30 {
				t.Fatalf("only %d views", views)
			}
			w.quiet = false
			w.wrote("a page that applies patches, against full looks at the same states",
				object{"seed": seed, "acts": acts},
				object{"views": views, "compared": compared, "views where they differ": differences})
			if len(differences) > 0 {
				t.Fatal(differences)
			}
			p.do(object{"op": "close"})
			p.raw("!exit 0")
			w.ends()
			w.verifies()
		})
	}
}

// What takes the place of what, and what a report about another view does.
func TestFollowing(t *testing.T) {
	w := withStudio(t, "following", "-grants", grantsFile(t, append(editors(), object{"actor": "human", "name": "post", "command": []string{"/bin/cat"}})...))
	p := w.studio()
	p.fails(object{"op": "look", "session": p.session(), "core": "canvas", "follow": "yes"}, "true or false")
	first := p.follows("canvas")
	p.fails(object{"op": "look", "session": p.session(), "core": "canvas", "follow": true, "state": first.State}, "only the present")
	a := w.does("landed", "ai", stroke(1, 1, 2, 2))
	second := p.follows("canvas") // takes the place of the first, and is full
	same(t, "full", []any{second.Base, second.names()}, []any{(*int)(nil), []string{at(a.Act)}})
	b := w.does("landed", "ai", stroke(1, 1, 2, 3))
	before := p.stats()
	p.reports(first) // an earlier view: written down, and nothing else
	same(t, "nothing yet", p.stats(), before)
	p.reports(second)
	patch := p.shown()
	same(t, "it continues the second", []any{*patch.Base, patch.names()}, []any{second.View, []string{at(b.Act)}})
	l := logOf(t, w.data())
	same(t, "both reports are there", []bool{l.views[first.View].installed, l.views[second.View].installed}, []bool{true, true})

	// A look that does not follow changes nothing, and an act is a report.
	p.reports(p.looksAt("canvas"))
	w.does("erased", "ai", erase(at(a.Act)), nameOf(stroke(1, 1, 2, 2)))
	c := p.act("human", patch, stroke(1, 1, 2, 4))
	next := p.shown()
	same(t, "one place emptied, one filled", next.pairs(), [][2]string{{at(a.Act), ""}, {at(c.Act), nameOf(stroke(1, 1, 2, 4))}})
	same(t, "mine", next.Mine, []int{c.Act})
	same(t, "its rank", []int{next.Places[0].rank, next.Places[1].rank}, []int{0, 2})

	// What was put and taken away again is not in a patch, nor what was only put as another's.
	d := w.does("landed", "ai", stroke(7, 7, 8, 8))
	w.does("undone", "ai", undo(d.Act))
	p.reports(next)
	empty := p.shown()
	same(t, "nothing holds anything else", []any{len(empty.Places), len(empty.Mine), empty.State != next.State}, []any{0, 0, true})

	// Two cores, each followed by itself. An act that starts a command reports too.
	box := p.follows("outbox")
	p.reports(empty)
	w.does("landed", "ai", stroke(7, 7, 8, 9))
	one := p.shown()
	same(t, "of the canvas", one.Core, "canvas")
	w.do(w.outbox("ai", object{"send": 1.0, "to": "nobody"}))
	other := w.lookAt("human", "outbox", nil)
	into[result](t, w.do(act("human", other, object{"send": 1.0, "to": "post"})))
	r := into[result](t, p.do(act("human", box, object{"send": 2.0, "to": "post"})))
	behind := p.shown() // because of the report, before the command has ended
	same(t, "what the other act put", []any{len(behind.Places), *behind.Base}, []any{1, box.View})
	p.reports(behind)
	same(t, "and what this one put", p.shown().names(), []string{at(r.Act)})
	p.do(object{"op": "close"})
	p.raw("!exit 0")
	w.ends()
	w.verifies()
}

// A session that ended is not followed any more, and one on stdin follows like any other.
func TestFollowingEnds(t *testing.T) {
	w := withStudio(t, "following-ends")
	p := w.studio()
	p.reports(p.follows("canvas"))
	v := w.looks(object{"session": w.session("ai"), "core": "canvas", "follow": true})
	w.reports(v)
	w.does("landed", "ai", stroke(1, 1, 2, 2))
	gone := p.shown()
	w.reports(w.shown())
	p.reports(gone)
	p.raw("!exit 1")
	p = w.studio()
	r := w.act("ai", v, stroke(1, 1, 2, 3))
	same(t, "on stdin", w.shown().names(), []string{at(r.Act)})
	w.stdin.Close()
	p.reports(p.follows("canvas"))
	p.act("human", p.looksAt("canvas"), stroke(1, 1, 2, 4))
	same(t, "to Studio", len(p.shown().Places), 1)
	l := logOf(t, w.data())
	last := 0
	for _, c := range l.crossings {
		if c.Base != 0 {
			last++
		}
	}
	same(t, "patches", last, 4)
	p.do(object{"op": "close"})
	p.raw("!exit 0")
	w.ends()
	w.verifies()
}

// The answer to an act comes before the view it gives rise to.
func TestAnswerBeforeView(t *testing.T) {
	w := start(t, "answer-before-view")
	v := w.looks(object{"session": w.session("human"), "core": "canvas", "follow": true})
	id := w.ask(act("human", v, stroke(1, 1, 2, 2)))
	a, b := w.line(), w.line()
	same(t, "in this order", []any{a["id"], a["done"] != nil, b["base"]}, []any{any(id), true, float64(v.View)})
}

// Changed logs of a page that follows.
func TestVerifyFollowing(t *testing.T) {
	w := withStudio(t, "verify-following")
	p := w.studio()
	v := p.follows("canvas")
	for i := range 3 {
		p.act("human", v, stroke(1, 1, 2, float64(i)))
		v = p.shown()
	}
	p.do(object{"op": "close"})
	p.raw("!exit 0")
	w.ends()
	w.verifies()
	data := w.data()
	patches := 0
	for name, row := range map[string]struct {
		change func(c *Crossing, l *Log) bool
		why    string
	}{
		"another-base": {func(c *Crossing, l *Log) bool {
			if patches++; patches == 2 {
				c.Base = l.views[c.Base].base.n
				return true
			}
			return false
		}, "does not continue"},
		"no-base":         {func(c *Crossing, l *Log) bool { c.Base = 0; return true }, "does not say what it continues"},
		"another-session": {func(c *Crossing, l *Log) bool { c.Session = "s1"; return true }, "no such session"},
	} {
		t.Run(name, func(t *testing.T) {
			patches = 0
			w := newWorld(t, "following-"+name)
			done := false
			w.changed(data, func(entries []*Entry) []*Entry {
				return each(entries, func(e *Entry, c *Crossing, l *Log) {
					if c.Base != 0 && !done {
						done = row.change(c, l)
					}
				})
			})
			reported(t, w, data, row.why)
		})
	}
	t.Run("a-view-left-out", func(t *testing.T) {
		w := newWorld(t, "following-a-view-left-out")
		w.changed(data, func(entries []*Entry) []*Entry {
			for i, e := range entries {
				if last := len(e.Crossings) - 1; e.Crossings[last].Base != 0 {
					e.Crossings = e.Crossings[:last]
					return entries[:i+1]
				}
			}
			return entries
		})
		reported(t, w, data, "was not told")
	})
}
