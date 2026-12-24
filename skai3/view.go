package main

// view is what somebody who looks at a state is told.
func (l *Log) view(actor string, s State) object {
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
	for _, place := range s.filled {
		if h := s.holds(place).handle; h != "" {
			places = append(places, list{place, h})
			under(h)
		}
	}
	for _, m := range s.states[1 : s.i+1] {
		if m.by == actor {
			mine = append(mine, num(m.act))
		}
	}
	return object{"state": s.name(), "places": places, "mine": mine, "handles": handles}
}
