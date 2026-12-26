package main

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// readOnly reads a log for verify and index, and says so if its last line was not finished.
func readOnly(path string, each func(*Entry) error) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	kept, err := scan(data, each)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if kept < len(data) {
		fmt.Fprintf(os.Stderr, "skai3: the last line is not finished: %d bytes left out\n", len(data)-kept)
	}
	return nil
}

func print(out io.Writer, o object) error {
	line, err := encode(o)
	if err == nil {
		_, err = out.Write(append(line, '\n'))
	}
	return err
}

// repeats says which of the supervisor's functions come out the same when they are run again.
func repeats(kind string) bool {
	switch kind {
	case "read", "seen", "change", "put", "authority", "look", "session":
		return true
	}
	return false
}

// verify runs again what can be, and checks that everything follows from what is
// before it. It is told what runs cores so that a test can bring one that does not repeat.
// The code is what to exit with.
func verify(path string, cores runner, out io.Writer) (code int, err error) {
	l := newLog()
	checked, differ, broken, stopped, inconclusive := 0, 0, 0, 0, 0
	breaks := func(b *breach) error {
		broken++
		return print(out, object{"n": num(b.n), "broken": clean(b.why)})
	}
	// again runs a crossing again, and says if it came out as something else.
	again := func(c Crossing, z *Handle) error {
		checked++
		if z.Name == c.Z {
			return nil
		}
		differ++
		return print(out, object{"n": num(c.N), "recorded": c.Z, "again": z.Name})
	}
	err = readOnly(path, func(e *Entry) error {
		if err := l.know(e); err != nil {
			return err
		}
		var form form
		for i, c := range e.Crossings {
			if err := l.named(c); err != nil {
				return &breach{c.N, err.Error()}
			}
			// One that names a later one is reported, and read on as if it named none.
			why := c.later()
			if c = c.earlier(); why == nil {
				why = l.follows(c)
			}
			f, x, z := l.handles[c.F], l.handles[c.X], l.handles[c.Z]
			switch k := kind(f); {
			case c.Of != 0 || z == nil:
			case k == "core":
				if _, is := stoppedBy(z); is { // that was seen, and not made
					stopped++
					break
				}
				made, err := cores.run(l.act(c.After), f, l.opened(x))
				if err != nil {
					return err
				}
				last := made[len(made)-1]
				if which, is := stoppedBy(last); is {
					inconclusive++
					err = print(out, object{"n": num(c.N), "inconclusive": which})
				} else {
					err = again(c, last)
				}
				if err != nil {
					return err
				}
			case repeats(k):
				if z, err := l.run(f, x); err != nil {
					why = errors.Join(why, err)
				} else if err := again(c, z); err != nil {
					return err
				}
			}
			if err := l.take(c); why == nil {
				why = err
			}
			if err := form.next(l, c); why == nil {
				why = err
			}
			if why == nil && i == len(e.Crossings)-1 {
				why = form.ends(l)
			}
			if why != nil {
				if err := breaks(&breach{c.N, why.Error()}); err != nil {
					return err
				}
			}
		}
		return nil
	})
	var b *breach
	if errors.As(err, &b) { // nothing can be said of what comes after it
		err = breaks(b)
	}
	if err != nil {
		return 1, err
	}
	if differ+broken > 0 {
		code = 1
	} else if inconclusive > 0 {
		code = 2
	}
	return code, print(out, object{
		"checked": num(checked), "differ": num(differ), "broken": num(broken),
		"stopped": num(stopped), "inconclusive": num(inconclusive), "open": l.open(),
	})
}

// follows checks that c is what the log so far calls for.
func (l *Log) follows(c Crossing) error {
	if c.Of != 0 {
		return l.comesOut(c)
	}
	f, x := l.handles[c.F], l.handles[c.X]
	k := kind(f)
	if l.config == nil && k != "boot" {
		return errors.New("the first crossing of a log is a boot")
	}
	switch k {
	case "boot":
		if f.Name != boot.Name || x.Name != nothing.Name || !c.has(Crossing{}) {
			return errors.New("a boot is given nothing")
		}
		return nil // take reads the configuration
	case "session", "studio":
		if k == "studio" && f.Name != l.config.studio || k == "session" && f.Name != session.Name {
			return errors.New("the configuration names another")
		}
		to := x.str("to")
		if k == "studio" && to != l.config.actor {
			return errors.New("Studio is for somebody else")
		}
		if x.Name != handle(object{"to": to}, l.config.Name).Name || !isActor(to) || !c.has(Crossing{}) {
			return errors.New("a session is opened for an actor under the present configuration")
		}
		return nil
	case "watch", "terminate":
		return l.observes(c, f, x, l.handles[c.Z])
	case "look":
		return l.shows(c, f, x)
	case "page":
		return l.reports(c, f)
	case "actor":
		return l.starts(c, f, x)
	}
	if c.After == 0 {
		return errors.New("only an action has this, and it follows from nothing")
	}
	if !c.has(Crossing{After: c.After}) {
		return errors.New("only an act has a request id, a session or a delivery")
	}
	wantF, wantX, err := l.next(c.After)
	switch {
	case err != nil:
		return err
	case wantF == nil:
		return fmt.Errorf("the action had ended with crossing %d", c.After)
	case wantF.Name != c.F:
		return fmt.Errorf("something else acts after crossing %d", c.After)
	case wantX.Name != c.X:
		return errors.New("it was not given what was there to be given")
	}
	return nil
}

// has says whether c has just these besides its n, f, x and z.
func (c Crossing) has(these Crossing) bool {
	these.N, these.F, these.X, these.Z = c.N, c.F, c.X, c.Z
	return c == these
}

// present is a session that can still be connected, as far as the log can tell.
func (l *Log) present(name string) (*Session, error) {
	s := l.sessions[name]
	if s == nil || s.n < l.booted {
		return nil, errors.New("there is no such session since the last boot")
	}
	return s, nil
}

// comesOut checks what came out of a started crossing.
func (l *Log) comesOut(c Crossing) error {
	started, z := l.at(c.Of), l.handles[c.Z]
	if started.F == "" {
		return errors.New("nothing was started there")
	}
	if c.Of < l.booted {
		return errors.New("it was started before the last boot, so nobody saw what came out")
	}
	o, _ := z.Value.(object)
	_, unrun := o["unrun"].(string)
	unrun = unrun && len(o) == 1
	_, exit := whole(o["exit"])
	form := false
	switch kind(l.handles[started.F]) {
	case "command":
		_, isText := o["stderr"].(string)
		form = unrun || exit && isText && has(o, "exit", "output", "stderr")
	case "studio":
		_, signal := o["signal"].(string)
		form = unrun || (exit || signal) && len(o) == 1
		if s := l.sessions[sessionName(c.Of)]; form && (s == nil || unrun == s.disconnected) {
			return errors.New("a Studio that ran is disconnected before its exit, and no other is")
		}
	case "terminate":
		_, wrong := o["error"].(string)
		form = (o["signalled"] == true || wrong) && len(o) == 1
	}
	if !form || len(z.Parts) != 0 {
		return errors.New("this does not come out of what was started")
	}
	return nil // take checks that it was waited for
}

// observes checks what the supervisor saw of a Studio, or did to it.
func (l *Log) observes(c Crossing, f, x, z *Handle) error {
	s, err := l.present(c.Session)
	if err != nil {
		return err
	}
	if !c.has(Crossing{Session: c.Session}) || l.at(s.n).F != x.Name || kind(x) != "studio" || l.outputName(s.n) != "" {
		return errors.New("that session is not of this Studio, or it has exited")
	}
	if f.Name == terminate.Name {
		return nil
	}
	saw, why := z.str("saw"), z.str("why")
	if f.Name != watch.Name || c.Z != handle(object{"saw": saw, "why": why}).Name {
		return errors.New("this is not something that is seen of a Studio")
	}
	if fits, known := map[string]bool{"disconnected": true, "silent": !s.silent, "back": s.silent}[saw]; !known || !fits || s.disconnected {
		return fmt.Errorf("it cannot be seen %q now", saw)
	}
	return nil
}

// shows checks a view that was prepared.
func (l *Log) shows(c Crossing, f, x *Handle) error {
	s, err := l.present(c.Session)
	if err != nil {
		return err
	}
	if s.disconnected {
		return errors.New("that session has ended")
	}
	follow, _ := x.field("follow").(bool)
	if f.Name != look.Name || len(x.Parts) == 0 || !c.has(Crossing{Session: c.Session, Base: c.Base}) ||
		x.Name != viewInput(s.actor, follow, x.Parts...).Name {
		return errors.New("a view shows a state to the actor of its session")
	}
	state, known := l.states[x.Parts[0]] // or it is a core's first, that nobody saw yet
	if first := l.handles[x.Parts[0]].str("state"); !known && (!l.cores[first] || x.Parts[0] != firstState(first).Name) {
		return errors.New("that is not a state of a core that there was")
	}
	if follow && known && state != state.now() {
		return errors.New("only the present state is followed")
	}
	if c.Base == 0 {
		if len(x.Parts) != 1 {
			return errors.New("it does not say what it continues")
		}
		return nil
	}
	if !known || l.due(s, state.core) == nil || l.due(s, state.core).n != c.Base {
		return errors.New("it does not continue the last view that was installed, or was not due")
	}
	if len(x.Parts) != 2 || x.Parts[1] != l.views[c.Base].state.name() {
		return errors.New("its base has another state")
	}
	return nil
}

// reports checks that a page says of a view what it can say.
func (l *Log) reports(c Crossing, f *Handle) error {
	view := l.views[c.Delivery]
	if view == nil || view.session.name != c.Session {
		return errors.New("that view was not prepared for this session")
	}
	if _, err := l.present(c.Session); err != nil {
		return err
	}
	shown := l.at(c.Delivery)
	if f.Name != page(view.session.actor).Name || c.X != shown.X || c.Z != shown.Z ||
		!c.has(Crossing{Session: c.Session, Delivery: c.Delivery}) {
		return errors.New("a report says what the view said")
	}
	if view.installed {
		return errors.New("that view was reported before")
	}
	return nil
}

// starts checks that an act could be made from what it names.
func (l *Log) starts(c Crossing, f, x *Handle) error {
	by := f.str("actor")
	if f.Name != actor(by).Name || !isActor(by) || !isID(c.ID) ||
		!c.has(Crossing{ID: c.ID, Session: c.Session, Delivery: c.Delivery}) {
		return errors.New("an act is somebody's, with a request id")
	}
	view := l.views[c.Delivery]
	if view == nil || view.session.name != c.Session || view.session.actor != by {
		return errors.New("the act names a view that was not prepared for this actor in this session")
	}
	scene, err := readScene(x)
	if err != nil {
		return err
	}
	if view.state.name() != scene.state {
		return errors.New("the act was made from another state than its view shows")
	}
	if l.config.cores[view.state.core] == "" {
		return errors.New("the configuration has no such core")
	}
	return l.waitsFor(scene, c.ID, by, view.state.core)
}

// form is what is known so far of how an entry is made up: reports, then one thing, then
// the views that it gave rise to.
type form struct {
	thing int // the first crossing of the one thing
	last  int // its last
	views int // the session of the last view, if they have begun
}

func (e *form) next(l *Log, c Crossing) error {
	switch k := kind(l.handles[c.F]); {
	case c.Of == 0 && k == "page":
		if e.thing != 0 || e.views != 0 {
			return errors.New("a report comes first in its entry")
		}
		return nil
	case c.Base != 0:
		s := l.sessions[c.Session]
		if s == nil || s.n < e.views {
			return errors.New("views are in the order in which their sessions were opened")
		}
		e.views = s.n
		return nil
	case e.views != 0:
		return errors.New("a view that an entry gives rise to comes last in it")
	}
	from := c.After
	if from == 0 {
		more := e.thing != 0
		e.thing, e.last = c.N, c.N
		if c.Of != 0 {
			e.last = c.Of
		}
		if more {
			return errors.New("an entry is about one thing")
		}
		return nil
	}
	last := e.last
	if e.last = c.N; last != from {
		return errors.New("an action goes on in its entry")
	}
	return nil
}

// ends checks that an entry stops where one may: at an answer, or at a command.
func (e *form) ends(l *Log) error {
	if e.last != 0 && !l.sceneless(e.last) {
		if l.outputName(e.last) == "" {
			if e.views != 0 {
				return errors.New("a view does not go with an action that has not ended")
			}
			return nil // one that is due has the next entry
		}
		if f, _, err := l.next(e.last); err != nil || f != nil {
			return errors.New("the action stops here before it has ended")
		}
	}
	// Only of Studio does the log say whether it is still there to be told.
	if s := l.studio; s != nil && s.n > l.booted && !s.disconnected {
		for _, core := range keys(s.follows) {
			if l.due(s, core) != nil {
				return fmt.Errorf("the page that follows %s is behind, and was not told", core)
			}
		}
	}
	return nil
}

// sceneless says that crossing n is not part of an action.
func (l *Log) sceneless(n int) bool { return kind(l.handles[l.at(l.act(n)).F]) != "actor" }

// index prints, for each function and input, every time it was given and what came out.
func index(path string, out io.Writer) error {
	l := newLog()
	if err := readOnly(path, l.takeEntry); err != nil {
		return err
	}
	type given struct{ f, x string }
	observed := map[given]list{}
	var order []given
	for _, c := range l.crossings {
		if c.Of != 0 {
			continue
		}
		g := given{c.F, c.X}
		if observed[g] == nil {
			order = append(order, g)
		}
		var z any
		if name := l.outputName(c.N); name != "" {
			z = name
		}
		observed[g] = append(observed[g], object{"n": num(c.N), "z": z})
	}
	for _, g := range order {
		if err := print(out, object{"f": g.f, "x": g.x, "observed": observed[g]}); err != nil {
			return err
		}
	}
	return nil
}
