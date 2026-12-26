package main

import (
	"errors"
	"fmt"
	"sort"
)

// Log is the crossings in order, and what can be worked out from them. Nothing here
// runs a function: it is built in one way, whether a crossing just happened or was read.
type Log struct {
	entries   int
	handles   map[string]*Handle
	crossings []Crossing

	follower map[int]int        // the crossing that follows from each
	result   map[int]int        // the crossing that says what came out of a started one
	acts     map[string]int     // by request id
	places   map[string]*Places // by core name
	states   map[string]State   // by handle

	configs  map[string]*Configuration // by handle
	config   *Configuration            // of the latest boot, nil before the first
	cores    map[string]bool           // the names that any configuration had
	booted   int                       // that boot
	sessions map[string]*Session
	studio   *Session      // the last one of a Studio, or nil
	views    map[int]*View // by delivery id
}

// Session is one connection of one actor.
type Session struct {
	name  string
	actor string
	n     int // the crossing that opened it

	studio               bool // or else it was opened on stdin
	disconnected, silent bool // what was last observed of a Studio

	follows map[string]*Following // by core name
}

// Following is how a session keeps up with a core.
type Following struct {
	outstanding *View // prepared, and not reported installed. There is no other
	installed   *View // what a patch would continue
}

// View is a state that was prepared for a session.
type View struct {
	n         int
	session   *Session
	state     State
	follow    bool
	base      *View // that it continues, or nil if it is a full look
	installed bool  // its page said so
}

// Places is everything one core's places ever held.
type Places struct {
	core   string
	states []madeState
	held   map[string][]heldSince
	filled []string       // in the order they were first filled
	rank   map[string]int // where each of these is in it
	actors map[int]string // who made each act that made a state
}

// madeState is a state and the act that made it. The first state has none.
type madeState struct {
	name   string
	act    int
	by     string
	places []string // that it put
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
		places:   map[string]*Places{},
		states:   map[string]State{},
		configs:  map[string]*Configuration{},
		cores:    map[string]bool{},
		sessions: map[string]*Session{},
		views:    map[int]*View{},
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

// takeEntry takes an entry in, if everything in it follows as far as opening a log has to know.
func (l *Log) takeEntry(e *Entry) error {
	if err := l.know(e); err != nil {
		return err
	}
	for _, c := range e.Crossings {
		err := l.named(c)
		if err == nil {
			err = c.later()
		}
		if err == nil {
			err = l.take(c)
		}
		if err != nil {
			return &breach{c.N, err.Error()}
		}
	}
	return nil
}

// know adds an entry's handles.
func (l *Log) know(e *Entry) error {
	for _, h := range e.Handles {
		if l.handles[h.Name] != nil {
			return &breach{e.uses(h.Name), h.Name + " is recorded twice"}
		}
		for _, part := range h.Parts {
			if l.handles[part] == nil {
				return &breach{e.uses(part), fmt.Sprintf("%s has a part that was not recorded before it: %s", h.Name, part)}
			}
		}
		l.handles[h.Name] = h
	}
	l.entries++
	return nil
}

// named checks that the handles a crossing names are recorded.
func (l *Log) named(c Crossing) error {
	for _, name := range []string{c.F, c.X, c.Z} {
		if name != "" && l.handles[name] == nil {
			return errors.New("it names a handle that is not recorded: " + name)
		}
	}
	return nil
}

// later checks that a crossing names no later one, nor itself.
func (c Crossing) later() error {
	if c != c.earlier() {
		return errors.New("it names a later one")
	}
	return nil
}

// earlier is a crossing without what it names that was not before it.
func (c Crossing) earlier() Crossing {
	for _, n := range []*int{&c.After, &c.Of, &c.Delivery, &c.Base} {
		if *n < 0 || *n >= c.N {
			*n = 0
		}
	}
	return c
}

// take adds a crossing whose handles are known, and works out what it changes.
func (l *Log) take(c Crossing) error {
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
	k := kind(f)
	if (k == "command" || k == "studio" || k == "terminate") != (z == nil) {
		return errors.New("a command, a Studio and its end, and only these, are recorded before they are run")
	}
	if l.config == nil && k != "boot" {
		return errors.New("nothing comes before a boot")
	}
	switch k {
	case "boot":
		config, err := l.configuration(z)
		if err != nil {
			return err
		}
		if l.config != nil && l.config.log != config.log {
			return errors.New("this boot is of another log")
		}
		l.config, l.booted = config, c.N
		l.configs[z.Name] = config
		for name := range config.cores {
			l.cores[name] = true
		}
	case "session", "studio":
		name := sessionName(c.N)
		s := &Session{name: name, actor: x.str("to"), n: c.N, studio: k == "studio", follows: map[string]*Following{}}
		l.sessions[name] = s
		if s.studio {
			l.studio = s
		}
	case "watch":
		s := l.sessions[c.Session]
		if s == nil {
			return errors.New("there is no such session")
		}
		switch z.str("saw") {
		case "disconnected":
			s.disconnected = true
		case "silent":
			s.silent = true
		case "back":
			s.silent = false
		}
	case "look":
		s := l.sessions[c.Session]
		// Only the log says what is a state: looking at a core's first is what makes it one.
		if core := z.str("state"); core != "" && z.Name == firstState(core).Name {
			l.placesOf(core)
		}
		state, ok := l.states[z.Name]
		if s == nil || !ok {
			return errors.New("it shows something that is not a state, or to nobody")
		}
		view := &View{n: c.N, session: s, state: state, follow: x.field("follow") == true, base: l.views[c.Base]}
		if c.Base != 0 && (view.base == nil || !view.follow || view.base.state.Places != state.Places) {
			return errors.New("it continues something that it cannot")
		}
		l.views[c.N] = view
		if view.follow {
			if s.follows[state.core] == nil {
				s.follows[state.core] = &Following{}
			}
			s.follows[state.core].outstanding = view // in the place of what was
		}
	case "page":
		return l.install(c.Delivery)
	case "actor":
		if l.acts[c.ID] != 0 {
			return errors.New("its request id was used before")
		}
		l.acts[c.ID] = c.N
		return l.install(c.Delivery)
	case "put":
		if z.field("failed") == nil {
			return l.move(x, z)
		}
	}
	return nil
}

// install takes note that a page had a view installed.
func (l *Log) install(n int) error {
	view := l.views[n]
	if view == nil {
		return errors.New("it names a view that was not prepared")
	}
	view.installed = true
	if f := view.session.follows[view.state.core]; view.follow && f.outstanding == view {
		f.outstanding, f.installed = nil, view
	}
	return nil
}

// due is the view that the next one for this session and core continues, or nil if there is
// to be none: nothing is followed, one is outstanding, or the page has the present state.
func (l *Log) due(s *Session, core string) *View {
	f := s.follows[core]
	if f == nil || f.outstanding != nil || f.installed == nil || f.installed.state == l.places[core].now() {
		return nil
	}
	return f.installed
}

func sessionName(n int) string { return fmt.Sprintf("s%d", n) }

func (l *Log) placesOf(core string) *Places {
	p := l.places[core]
	if p == nil {
		first := firstState(core)
		p = &Places{core: core, held: map[string][]heldSince{}, rank: map[string]int{}, actors: map[int]string{}, states: []madeState{{name: first.Name}}}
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
func (l *Log) move(x, z *Handle) error {
	wrong := errors.New("a put does not follow the state it should")
	if len(x.Parts) < 2 || len(z.Parts) == 0 || x.Parts[0] != z.Parts[0] {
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
	after := before.next(madeState{z.Name, act, by, keys(changed)})
	l.states[z.Name] = after
	after.actors[act] = by
	for _, place := range keys(changed) {
		now := changed[place][1]
		if _, ranked := after.rank[place]; now.handle != "" && !ranked {
			after.rank[place] = len(after.filled)
			after.filled = append(after.filled, place)
		}
		after.held[place] = append(after.held[place], heldSince{after.i, now})
	}
	return nil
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

// everHeld says whether a place held just this in this state or an earlier one of its core.
func (s State) everHeld(place string, h Held) bool {
	if h == (Held{}) {
		return true // before it was ever filled
	}
	for _, past := range s.held[place] {
		if past.state <= s.i && past.Held == h {
			return true
		}
	}
	return false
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
