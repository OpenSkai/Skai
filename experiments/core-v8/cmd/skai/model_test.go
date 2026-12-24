package main

import (
	"fmt"
	"math/rand"
	"sort"
	"strings"
	"testing"
)

// A second version of the canvas's rules, slow and obvious. It keeps a full
// picture of the canvas at every version, and works out everything it needs by
// comparing pictures. The build keeps only what each version set.
type picture map[string]item

type model struct {
	names  []string // of every version, oldest first
	at     map[string]picture
	author map[string]string
	into   map[string]string // from a combined item to what it became, by version
}

func (p picture) here(name string) bool { i, ok := p[name]; return ok && !i.Gone }

func (p picture) loops() bool {
	for name := range p {
		at := name
		for range p {
			at = p[at].From
		}
		if _, ok := p[at]; ok { // as many steps as there are items, and not at the center
			return true
		}
	}
	return false
}

func (p picture) center(name string) (at pt) {
	for ; name != center; name = p[name].From {
		at[0] += p[name].Dx
		at[1] += p[name].Dy
	}
	return at
}

// changed is every item that is not in both pictures alike.
func changed(before, after picture) (names []string) {
	for name, i := range after {
		if was, ok := before[name]; !ok || was != i {
			names = append(names, name)
		}
	}
	return names
}

// request is what an actor asks for, before it is a handle.
type request struct {
	op, what string
	lasts    []string
	from     string
	dx, dy   float64
}

func (m *model) index(version string) int {
	for i, name := range m.names {
		if name == version {
			return i
		}
	}
	return -1
}

// meant is the item that this version is the last of.
func (m *model) meant(last string) string {
	gone := ""
	for name, i := range m.at[last] {
		if i.Last == last && !i.Gone {
			return name
		} else if i.Last == last {
			gone = name
		}
	}
	return gone
}

// told is the current last of what became of an item.
func (m *model) told(names []string) []string {
	now, lasts := m.at[m.names[len(m.names)-1]], map[string]bool{}
	for _, name := range names {
		for now[name].Gone {
			name = m.into[name+now[name].Last]
		}
		if now.here(name) {
			lasts[now[name].Last] = true
		}
	}
	out := []string{}
	for last := range lasts {
		out = append(out, last)
	}
	sort.Strings(out)
	return out
}

// decide returns what the canvas becomes, or why not and what is there now. The
// new version is called "new" until it has a name.
func (m *model) decide(who, frame string, r request) (picture, string, []string) {
	now, seen := m.at[m.names[len(m.names)-1]], m.at[frame]
	next := picture{}
	for name, i := range now {
		next[name] = i
	}
	if r.op == "undo" {
		v := r.lasts[0]
		n := m.index(v)
		if n == 0 {
			return nil, "the beginning", []string{}
		}
		before, after := m.at[m.names[n-1]], m.at[v]
		names := changed(before, after)
		told := m.told(names)
		if m.author[v] != who {
			return nil, "not its own", told
		}
		if n > m.index(frame) {
			return nil, "not in frame", told
		}
		for _, name := range names {
			if now[name] != after[name] {
				return nil, "changed", told
			}
			was, existed := before[name]
			if !existed {
				was = now[name]
				was.Gone, was.Last = true, "new"
			}
			next[name] = was
		}
		if next.loops() {
			return nil, "itself", told
		}
		return next, "", nil
	}

	var items, reached []string
	for _, last := range r.lasts {
		items = append(items, m.meant(last))
	}
	reached = append(reached, items...)
	if r.from != "" && r.from != center {
		reached = append(reached, r.from)
	}
	told := m.told(reached)
	for _, name := range reached {
		if !seen.here(name) {
			return nil, "not in frame", told
		}
	}
	if r.from != "" && r.from != center && !now.here(r.from) {
		return nil, "leans on what is gone", told
	}
	from := r.from
	if from == "" {
		from = center
	}
	if r.op == "copy" {
		next["new"] = item{"new", "new", now[items[0]].Thing, from, r.dx, r.dy, false}
		return next, "", nil
	}
	for n, name := range items {
		if !now.here(name) || now[name].Last != r.lasts[n] {
			return nil, "changed", told
		}
	}
	leave := func(name string) {
		i := next[name]
		i.Gone, i.Last = true, "new"
		next[name] = i
	}
	switch r.op {
	case "place":
		next["new"] = item{"new", "new", r.what, from, r.dx, r.dy, false}
	case "move":
		i := now[items[0]]
		i.Last, i.Dx, i.Dy = "new", r.dx, r.dy
		if r.from != "" {
			i.From = r.from
		}
		next[items[0]] = i
	case "remove":
		leave(items[0])
	case "combine":
		if items[0] == items[1] {
			return nil, "twice", told
		}
		first := now[items[0]]
		a, b := now.center(items[0]), now.center(items[1])
		at := []any{Object{"dx": 0, "dy": 0}, Object{"dx": b[0] - a[0], "dy": b[1] - a[1]}}
		what := nameOf(Object{"at": at}, first.Thing, now[items[1]].Thing)
		next["new"] = item{"new", "new", what, first.From, first.Dx, first.Dy, false}
		leave(items[0])
		leave(items[1])
	}
	if next.loops() {
		return nil, "itself", told
	}
	return next, "", nil
}

func (m *model) landed(who, name string, next picture) {
	p := picture{}
	_, made := next["new"]
	for k, i := range next {
		if i.Last == "new" {
			i.Last = name
			if made && i.Gone {
				m.into[k+name] = name
			}
		}
		if k == "new" {
			k, i.Item = name, name
		}
		p[k] = i
	}
	m.names, m.at[name], m.author[name] = append(m.names, name), p, who
}

func (m *model) compare(t *testing.T, version string, items []item) {
	t.Helper()
	got, last, order := picture{}, map[string]bool{}, -1
	for _, i := range items {
		got[i.Item] = i
		if !i.Gone && last[i.Last] {
			t.Fatalf("two things have the last %s", i.Last)
		}
		last[i.Last] = last[i.Last] || !i.Gone
		if n := m.index(i.Item); n <= order {
			t.Fatal("not in the order they were placed")
		} else {
			order = n
		}
	}
	same(t, "the canvas", got, m.at[version])
	where(items) // everything leads to the center
}

func TestRandomRacesAgainstTheSlowVersion(t *testing.T) {
	t.Parallel()
	reasons := map[string]int{}
	for seed := range int64(20) {
		r := rand.New(rand.NewSource(seed))
		j := newJournal(t)
		j.app(map[string]string{ // a core that combines anything
			"canvas/cores/pair.js": `exports.make = function* ({ value, parts }) { return { value, parts } }`,
		})
		start := func() *child {
			c := j.start("nosync:0")
			c.mount("c", "canvas")
			return c
		}
		c := start()
		m := &model{names: []string{center}, at: map[string]picture{center: {}}, author: map[string]string{}, into: map[string]string{}}
		type sight struct{ frame, version string }
		actors := []string{"human", "ai", "eve"}
		holds, works := map[string]sight{}, map[string]string{}
		core := nameOf(Object{"core": "canvas", "app": "canvas", "version": 1})
		n := func() float64 { return float64(r.Intn(4000)-2000) / 8 }
		undos := 2 + r.Intn(10) // some histories are mostly undoing
		for step := range 250 {
			who := actors[r.Intn(3)]
			now := m.names[len(m.names)-1]
			if holds[who].frame == "" || r.Intn(3) == 0 {
				if works[who] == "" {
					works[who] = nameOf(Object{"actor": who})
				}
				f := c.given(who)
				same(t, "the frame", f, nameOf(Object{"frame": []string{"canvas", who}}, nameOf(Object{"actor": who}), now, works[who]))
				holds[who] = sight{f, now}
			}
			held := holds[who]
			// Mostly what it was given, sometimes what is there now, or was once.
			look := m.at[held.version]
			switch r.Intn(8) {
			case 0:
				look = m.at[now]
			case 1:
				look = m.at[m.names[r.Intn(len(m.names))]]
			}
			var names []string
			for name := range look {
				if look.here(name) || r.Intn(10) == 0 {
					names = append(names, name)
				}
			}
			sort.Strings(names)
			pick := func() string { return names[r.Intn(len(names))] }
			last := func() string { return look[pick()].Last }
			q := request{op: "place", dx: n(), dy: n()}
			if len(names) > 0 && r.Intn(2) == 0 {
				q.from = pick()
			} else if r.Intn(4) == 0 {
				q.from = center
			}
			var from []any
			if q.from != "" {
				from = []any{q.from}
			}
			var output Object
			switch k := r.Intn(11 + undos); {
			case k < 3 || len(names) < 2 && k < 11:
				path := mark(pt{}, pt{n(), n()})
				q.what = nameOf(path["value"])
				output = place(path, q.dx, q.dy, from...)
			case k < 6:
				q.op, q.lasts = "move", []string{last()}
				output = move(q.lasts[0], q.dx, q.dy, from...)
			case k < 7:
				q.op, q.lasts = "copy", []string{last()}
				output = copyOf(q.lasts[0], q.dx, q.dy, from...)
			case k < 9:
				q = request{op: "remove", lasts: []string{last()}}
				output = remove(q.lasts[0])
			case k < 11:
				q = request{op: "combine", lasts: []string{last(), last()}}
				output = combine("pair", Object{}, q.lasts[0], q.lasts[1])
			default:
				// Often one of its own recent ones.
				v := m.names[r.Intn(len(m.names))]
				if r.Intn(6) > 0 {
					for i, tries := len(m.names)-1, r.Intn(4); i > 0 && tries >= 0; i-- {
						if m.author[m.names[i]] == who {
							v = m.names[i]
							tries--
						}
					}
				}
				q = request{op: "undo", lasts: []string{v}}
				output = undo(v)
			}
			next, why, told := m.decide(who, held.version, q)
			reply := c.do(act(who, held.frame, output))
			what := fmt.Sprintf("seed %d step %d: %+v (%q, %v)", seed, step, q, why, reply.Value["why"])
			parts := make([]any, 0)
			for _, p := range output["parts"].([]any) {
				if o, ok := p.(Object); ok {
					p = nameOf(o["value"])
				}
				parts = append(parts, p)
			}
			done := nameOf("run", nameOf(Object{"actor": who}), held.frame, nameOf(output["value"], parts...))
			if next == nil {
				reasons[q.op+": "+why]++
				same(t, what, reply.Value["status"], any("lost"))
				lost := c.get(reply.handle())
				same(t, what+" act", lost.Parts[0], done)
				got := append([]string{}, lost.Parts[1:]...)
				sort.Strings(got)
				same(t, what+" now", got, told)
				at, _ := c.state()
				same(t, "nothing moved", at, now)
			} else {
				reasons[q.op+" landed"]++
				same(t, what, reply.Value["status"], any("landed"))
				same(t, what+" parts", c.get(reply.handle()).Parts[:2], []string{now, done})
				m.landed(who, reply.handle(), next)
				_, items := c.state()
				m.compare(t, reply.handle(), items)
			}
			c.get(nameOf("run", core, nameOf("act", now, done), reply.handle()))
			works[who] = nameOf("work", works[who], reply.handle())
			if step%60 == 59 {
				c.close()
				c = start()
				at, items := c.state()
				same(t, "after a restart", at, m.names[len(m.names)-1])
				m.compare(t, at, items)
				old := m.names[r.Intn(len(m.names))]
				_, items = c.state(old)
				m.compare(t, old, items)
			}
		}
		c.close()
	}
	var all []string
	for reason, n := range reasons {
		all = append(all, fmt.Sprintf("%s: %d", reason, n))
	}
	sort.Strings(all)
	t.Log(strings.Join(all, ", "))
	for _, want := range []string{"place landed", "move landed", "copy landed", "remove landed", "combine landed", "undo landed", "undo: changed", "undo: not its own",
		"undo: not in frame", "move: changed", "move: itself", "move: not in frame", "move: leans on what is gone", "copy: not in frame", "place: leans on what is gone"} {
		if reasons[want] == 0 {
			t.Errorf("never saw %q", want)
		}
	}
}
