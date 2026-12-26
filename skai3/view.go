package main

import (
	"slices"
	"strings"
)

// tell is what a view says to whoever it was prepared for.
func (l *Log) tell(v *View) object {
	places, mine, handles := list{}, list{}, object{}
	var under func(name string)
	under = func(name string) {
		if handles[name] != nil {
			return
		}
		h := l.handles[name]
		handles[name] = h.text
		if _, isState := l.states[name]; isState {
			return
		}
		for _, part := range h.Parts {
			under(part)
		}
	}
	from, base := 0, any(nil) // the first state has nothing in it
	shown := v.state.filled
	if v.base != nil {
		from, base = v.base.state.i, num(v.base.n)
		shown = v.changed()
	}
	for _, place := range shown {
		h := v.state.holds(place).handle
		if h != "" {
			places = append(places, list{place, h, num(v.state.rank[place])})
			under(h)
		} else if v.base != nil {
			places = append(places, list{place, nil, num(v.state.rank[place])})
		}
	}
	for _, m := range v.state.states[from+1 : v.state.i+1] {
		if m.by == v.session.actor {
			mine = append(mine, num(m.act))
		}
	}
	return object{"view": num(v.n), "session": v.session.name, "core": v.state.core, "state": v.state.name(),
		"base": base, "places": places, "mine": mine, "handles": handles}
}

// changed lists the places that hold another handle than in the base state, by rank.
func (v *View) changed() []string {
	var out []string
	for _, m := range v.state.states[v.base.state.i+1 : v.state.i+1] {
		for _, place := range m.places {
			if v.state.holds(place).handle != v.base.state.holds(place).handle {
				out = append(out, place)
			}
		}
	}
	slices.SortFunc(out, func(a, b string) int {
		if by := v.state.rank[a] - v.state.rank[b]; by != 0 {
			return by
		}
		return strings.Compare(a, b)
	})
	return slices.Compact(out)
}
