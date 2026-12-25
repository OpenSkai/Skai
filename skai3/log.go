package main

import (
	"errors"
	"fmt"
	"sort"
)

// Log is the crossings in order, and what can be worked out from them. Nothing here
// runs a function: it is built in one way, whether a crossing just happened or was read.
type Log struct {
	v2        *evidence
	entries   int
	handles   map[string]*Handle
	crossings []Crossing

	follower map[int]int               // the crossing that follows from each
	result   map[int]int               // the crossing that says what came out of a started one
	acts     map[string]int            // by request id
	shown    map[string]map[string]int // actor, state: the crossing that first showed it
	places   map[string]*Places        // by core name
	states   map[string]State          // by handle
}

// Places is everything one core's places ever held.
type Places struct {
	core   string
	states []madeState
	held   map[string][]heldSince
	filled []string // in the order they were first filled
}

// madeState is a state and the act that made it. The first state has none.
type madeState struct {
	name string
	act  int
	by   string
}

// Held is what a place holds, "" for nothing, and the act that left it so.
type Held struct {
	handle string
	act    int
}

type heldSince struct {
	state int // the first state it is so in
	Held
}

// State is one state among those of its core.
type State struct {
	*Places
	i int
}

func newLog() *Log {
	return &Log{
		handles:  map[string]*Handle{},
		follower: map[int]int{},
		result:   map[int]int{},
		acts:     map[string]int{},
		shown:    map[string]map[string]int{},
		places:   map[string]*Places{},
		states:   map[string]State{},
	}
}

func (l *Log) at(n int) Crossing { return l.crossings[n-1] }

// output is what came out of crossing n, or nil if that is not known.
func (l *Log) output(n int) *Handle {
	return l.handles[l.outputName(n)]
}

func (l *Log) outputName(n int) string {
	if r := l.result[n]; r != 0 {
		n = r
	}
	return l.at(n).Z
}

// open lists what was about to be run and has no output.
func (l *Log) open() list {
	open := list{}
	for _, c := range l.crossings {
		if c.Z == "" && l.result[c.N] == 0 {
			open = append(open, num(c.N))
		}
	}
	return open
}

// know adds an entry's handles, and checks that everything it names is there.
func (l *Log) know(e *Entry) error {
	for _, h := range e.Handles {
		if l.handles[h.Name] != nil {
			return fmt.Errorf("%s is recorded twice", h.Name)
		}
		for _, part := range h.Parts {
			if l.handles[part] == nil {
				return fmt.Errorf("%s has a part that was not recorded before it: %s", h.Name, part)
			}
		}
		l.handles[h.Name] = h
	}
	for i, c := range e.Crossings {
		if c.N != len(l.crossings)+i+1 {
			return fmt.Errorf("crossing %d is out of order", c.N)
		}
		for _, name := range []string{c.F, c.X, c.Z} {
			if name != "" && l.handles[name] == nil {
				return fmt.Errorf("crossing %d names a handle that is not recorded: %s", c.N, name)
			}
		}
		if c.After >= c.N || c.Of >= c.N || c.After < 0 || c.Of < 0 {
			return fmt.Errorf("crossing %d follows from a later one", c.N)
		}
	}
	l.entries++
	return l.beginEntry(e)
}

// take adds a crossing whose handles are known, and works out what it changes.
func (l *Log) take(c Crossing) error {
	if _, err := l.stopped(c); err != nil {
		return err
	}
	if l.v2 != nil {
		if err := l.validateCrossing(c); err != nil {
			return err
		}
	} else if c.Session != "" || c.Receiving != "" || c.Delivery != 0 || c.Dependencies != nil || c.OmittedParts {
		return errors.New("v2 metadata in v1")
	}
	l.crossings = append(l.crossings, c)
	if c.Of != 0 {
		if l.outputName(c.Of) != "" || l.at(c.Of).F == "" {
			return fmt.Errorf("crossing %d was not waiting for an output", c.Of)
		}
		l.result[c.Of] = c.N
		return nil
	}
	if c.After != 0 {
		if l.follower[c.After] != 0 || l.outputName(c.After) == "" || l.at(c.After).F == "" {
			return fmt.Errorf("nothing can follow from crossing %d", c.After)
		}
		l.follower[c.After] = c.N
	}
	f, x, z := l.handles[c.F], l.handles[c.X], l.handles[c.Z]
	if (kind(f) == "command" || l.v2 != nil && isProcess(c.F)) != (z == nil) {
		return errors.New("a command, and only that, is recorded before it is run")
	}
	switch kind(f) {
	case "actor":
		if l.acts[c.ID] != 0 {
			return errors.New("its request id was used before")
		}
		l.acts[c.ID] = c.N
	case "look":
		// Only the log says what is a state: looking at a core's first is what makes it one.
		if core := z.str("state"); core != "" && z.Name == firstState(core).Name {
			l.placesOf(core)
		}
		if _, ok := l.states[z.Name]; !ok {
			return errors.New("it shows something that is not a state")
		}
		l.show(x.str("to"), z.Name, c.N)
	case "put":
		if z.field("failed") == nil {
			return l.move(c.N, x, z)
		}
	}
	return nil
}

func (l *Log) show(actor, state string, n int) {
	if l.shown[actor] == nil {
		l.shown[actor] = map[string]int{}
	}
	if l.shown[actor][state] == 0 {
		l.shown[actor][state] = n
	}
}

func (l *Log) placesOf(core string) *Places {
	p := l.places[core]
	if p == nil {
		first := firstState(core)
		p = &Places{core: core, held: map[string][]heldSince{}, states: []madeState{{name: first.Name}}}
		l.places[core] = p
		l.states[first.Name] = State{p, 0}
	}
	return p
}

func (p *Places) now() State              { return State{p, len(p.states) - 1} }
func (s State) name() string              { return s.states[s.i].name }
func (s State) next(m madeState) State    { s.states = append(s.states, m); return s.now() }
func (p *Places) isNew(place string) bool { return len(p.held[place]) == 0 }

// move makes the state that a put put out the present one.
func (l *Log) move(n int, x, z *Handle) error {
	wrong := errors.New("a put does not follow the state it should")
	if len(x.Parts) == 0 || len(z.Parts) == 0 || x.Parts[0] != z.Parts[0] {
		return wrong
	}
	before, ok := l.states[x.Parts[0]]
	if _, used := l.states[z.Name]; !ok || used || before != before.now() {
		return wrong
	}
	act, ok := whole(z.field("act"))
	if !ok {
		return wrong
	}
	changed, err := changes(z)
	if err != nil {
		return err
	}
	by := z.str("by")
	after := before.next(madeState{z.Name, act, by})
	l.states[z.Name] = after
	for _, place := range keys(changed) {
		now := changed[place][1]
		past := after.held[place]
		if now.handle != "" && !after.everFilled(place) {
			after.filled = append(after.filled, place)
		}
		after.held[place] = append(past, heldSince{after.i, now})
	}
	if l.shown[by][before.name()] != 0 {
		l.show(by, z.Name, n) // whoever knows a state and what was done to it knows the next
	}
	return nil
}

func (p *Places) everFilled(place string) bool {
	for _, h := range p.held[place] {
		if h.handle != "" {
			return true
		}
	}
	return false
}

// holds is what a place held in this state. A place never filled is empty since act 0.
func (s State) holds(place string) Held {
	past := s.held[place]
	i := sort.Search(len(past), func(i int) bool { return past[i].state > s.i })
	if i == 0 {
		return Held{}
	}
	return past[i-1].Held
}

// changes reads what each place held and holds, from a state that an act made.
func changes(state *Handle) (map[string][2]Held, error) {
	put, ok := state.field("put").(object)
	if !ok {
		return nil, errors.New("a state does not say what was put")
	}
	out := map[string][2]Held{}
	for place, v := range put {
		pair, _ := v.(list)
		if len(pair) != 2 {
			return nil, errors.New("a state does not say what a place held and holds")
		}
		was, err := heldIn(state, pair[0])
		if err != nil {
			return nil, err
		}
		now, err := heldIn(state, pair[1])
		if err != nil {
			return nil, err
		}
		out[place] = [2]Held{was, now}
	}
	return out, nil
}

// heldIn reads [index, act], an index into h's own parts.
func heldIn(h *Handle, v any) (Held, error) {
	if pair, _ := v.(list); len(pair) == 2 {
		name, isPart := part(h, pair[0])
		act, isAct := whole(pair[1])
		if isPart && isAct {
			return Held{name, act}, nil
		}
	}
	return Held{}, errors.New("a place holds something that is not [index, act]")
}

// part is the part of h at an index, or "" for null.
func part(h *Handle, index any) (name string, ok bool) {
	if index == nil {
		return "", true
	}
	i, ok := whole(index)
	if !ok || i < 0 || i >= len(h.Parts) {
		return "", false
	}
	return h.Parts[i], true
}

// written is a Held as [index, act], its handle added to the parts if it is not there.
func (c *contents) written(h Held) list { return list{c.index(h.handle), num(h.act)} }
