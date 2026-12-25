package main

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"unicode/utf8"
)

const maxWaiting = 64 // acts of one actor whose command has not ended

// Supervisor owns a log. One goroutine does everything here. Beside it only commands and
// Studio run, and lines are read and written.
type Supervisor struct {
	log   *Log
	file  *File
	entry Entry // what has happened and is not written yet
	cores *Cores
	waits waits

	arrivals chan arrival      // lines, taken while it is not ending
	events   chan func() error // everything else that happens beside

	host     *Conn    // stdin and stdout
	open     []opened // the sessions there are, in the order they were opened
	reports  []int    // views that were installed, which no entry says yet
	studio   *Studio
	restarts int

	running map[int]bool   // the acts whose command has not ended
	waiting map[string]int // how many of those each actor has
	ending  bool
	code    int
}

type opened struct {
	conn    *Conn
	session *Session
}

// openLog reads a log and takes it over. It runs nothing.
func openLog(path string, steps *Steps) (*Log, *File, error) {
	file, data, err := openFile(path, steps)
	if err != nil {
		return nil, nil, err
	}
	l, kept, err := readLog(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	if kept < len(data) {
		fmt.Fprintf(os.Stderr, "skai3: the last line was not finished: %d bytes moved to %s.cut\n", len(data)-kept, path)
	}
	return l, file, file.begin(path, data[kept:])
}

func readLog(data []byte) (l *Log, kept int, err error) {
	l = newLog()
	kept, err = scan(data, l.takeEntry)
	return l, kept, err
}

// boot records what was read at this start, before anything else is done.
func (s *Supervisor) boot(read settings) error {
	identity := ""
	if s.log.config != nil {
		identity = s.log.config.log
	} else {
		random := make([]byte, 16)
		_, _ = rand.Read(random) // it does not fail
		identity = fmt.Sprintf("%x", random)
	}
	made := read.configuration(identity)
	s.add(boot, nothing)
	s.add(made...)
	s.record(Crossing{F: boot.Name, X: nothing.Name, Z: made[len(made)-1].Name})
	return s.commit()
}

// serve takes one thing at a time, until it is to end and every command has.
func (s *Supervisor) serve() error {
	for !s.ending || len(s.running) > 0 {
		arrivals := s.arrivals
		if s.ending {
			arrivals = nil
		}
		var err error
		select {
		case a := <-arrivals:
			err = s.arrived(a)
			close(a.done)
		case event := <-s.events:
			err = event()
		}
		if err != nil {
			return err
		}
	}
	s.report()
	return s.commit()
}

func (s *Supervisor) end(code int) { s.ending, s.code = true, code }

// arrived deals with a line, or with the end of a connection. An error is one that ends the process.
func (s *Supervisor) arrived(a arrival) error {
	studio := a.conn.studio
	if a.err != nil && a.err != errTooLong {
		if studio != nil {
			return s.disconnected(studio, "its pipe ended")
		}
		s.leave(a.conn)
		if s.log.config.studio == "" {
			s.end(0)
		}
		return nil
	}
	if studio != nil {
		if studio.session.disconnected {
			return nil
		}
		if err := s.heard(studio); err != nil {
			return err
		}
	}
	if a.err != nil {
		return s.send(a.conn, object{"id": nil, "error": a.err.Error()})
	}
	return s.request(a.conn, a.line)
}

// leave ends the sessions of a connection.
func (s *Supervisor) leave(c *Conn) {
	s.open = slices.DeleteFunc(s.open, func(o opened) bool { return o.conn == c })
}

// request does what a line asks, and answers it.
func (s *Supervisor) request(from *Conn, line []byte) error {
	v, err := decode(line)
	if err != nil {
		return s.send(from, object{"id": echo(idOf(line)), "error": clean(err.Error())})
	}
	q, _ := v.(object)
	op, _ := q["op"].(string)
	switch {
	case op == "installed":
		return s.installed(from, q)
	case op == "pong" && from.studio != nil:
		if n, ok := whole(q["ping"]); ok && n == from.studio.pings {
			from.studio.waited = false
		}
		return nil
	}
	answer, act, err := s.do(from, op, q)
	switch {
	case err != nil:
		return s.send(from, object{"id": echo(q["id"]), "error": clean(err.Error())})
	case act != 0:
		return s.advance(act, from)
	}
	if err := s.commit(); err != nil {
		return err
	}
	answer["id"] = q["id"]
	return s.send(from, answer)
}

// echo is an id as it was sent, whatever that is, if it can be written at all.
func echo(id any) any {
	if _, err := encode(object{"id": id}); err != nil {
		return nil
	}
	return id
}

// idOf finds the id of a request that has something else in it that cannot be kept exactly.
// There is none in what is not JSON, which is always UTF-8, or is nested too deep to be read.
func idOf(line []byte) any {
	if !utf8.Valid(line) {
		return nil
	}
	var request struct {
		ID json.RawMessage `json:"id"`
	}
	if json.Unmarshal(line, &request) != nil {
		return nil
	}
	id, err := decode(request.ID)
	if err != nil {
		return nil
	}
	return id
}

// do checks a request before anything is recorded: after an error there is nothing to take
// back. It gives the answer, or else the act that is to be carried on until it has one.
func (s *Supervisor) do(from *Conn, op string, q object) (answer object, act int, err error) {
	if q == nil {
		return nil, 0, errors.New("a request is an object")
	}
	if id, _ := q["id"].(string); !isID(id) {
		return nil, 0, errors.New("an id is a text of 1 to 200 characters")
	}
	switch op {
	case "open":
		answer, err = s.openSession(from, q)
	case "look":
		answer, err = s.look(from, q)
	case "act":
		return s.act(from, q)
	case "stats":
		answer = s.stats()
	case "close":
		if from.studio == nil {
			return nil, 0, errStudioOnly
		}
		from.studio.closing = true
		s.goes(from.studio)
		answer = object{"closed": true}
	case "pong":
		err = errStudioOnly
	default:
		err = errors.New("op is open, look, installed, act, stats, close or pong")
	}
	return answer, 0, err
}

func (s *Supervisor) stats() object {
	return object{
		"syncs": num(s.file.syncs), "bytes": num(int(s.file.size)),
		"entries": num(s.log.entries), "crossings": num(len(s.log.crossings)), "open": s.log.open(),
	}
}

// openSession gives an actor on stdin a session.
func (s *Supervisor) openSession(from *Conn, q object) (object, error) {
	by, _ := q["by"].(string)
	if from.studio != nil {
		return nil, errors.New("Studio has its session already")
	}
	if !isActor(by) {
		return nil, errors.New("by is a text of 1 to 100 characters")
	}
	if err := s.busy(by); err != nil {
		return nil, err
	}
	n := s.give(session, handle(object{"to": by}, s.log.config.Name), Crossing{})
	made := s.log.sessions[sessionName(n)]
	from.actors[by] = true
	s.open = append(s.open, opened{from, made})
	return object{"session": made.name, "actor": by, "log": s.log.config.log}, nil
}

// session is the one of this name, if this connection opened it.
func (s *Supervisor) session(from *Conn, name any) *Session {
	for _, o := range s.open {
		if o.conn == from && o.session.name == name {
			return o.session
		}
	}
	return nil
}

// busy is the answer to any request of an actor for whom enough commands run.
func (s *Supervisor) busy(by string) error {
	if s.waiting[by] >= maxWaiting {
		return errors.New("busy")
	}
	return nil
}

func (s *Supervisor) look(from *Conn, q object) (object, error) {
	to := s.session(from, q["session"])
	if to == nil {
		return nil, errors.New("that is not a session of this connection")
	}
	if err := s.busy(to.actor); err != nil {
		return nil, err
	}
	core, _ := q["core"].(string)
	if !s.log.cores[core] {
		return nil, fmt.Errorf("there is no core %q", core)
	}
	follow, isBool := q["follow"].(bool)
	if q["follow"] != nil && !isBool {
		return nil, errors.New("follow is true or false")
	}
	shown := firstState(core)
	if p := s.log.places[core]; p != nil {
		shown = s.log.handles[p.now().name()]
	}
	if asked := q["state"]; asked != nil {
		if follow {
			return nil, errors.New("only the present state can be followed")
		}
		name, _ := asked.(string)
		if state, ok := s.log.states[name]; (!ok || state.core != core) && name != firstState(core).Name {
			return nil, fmt.Errorf("that is not a state of %s", core)
		}
		if name != shown.Name {
			shown = s.log.handles[name]
		}
	}
	s.add(shown)
	n := s.give(look, viewInput(to.actor, follow, shown.Name), Crossing{Session: to.name})
	return s.log.tell(s.log.views[n]), nil
}

// installed takes a report of a page. It is written with whatever is written next.
func (s *Supervisor) installed(from *Conn, q object) error {
	at := s.session(from, q["session"])
	n, _ := whole(q["view"])
	view := s.log.views[n]
	if at == nil || view == nil || view.session != at || view.installed || slices.Contains(s.reports, n) {
		return nil
	}
	s.reports = append(s.reports, n)
	if f := at.follows[view.state.core]; f != nil && f.outstanding == view && view.state != view.state.now() {
		s.report()
		return s.catchUp()
	}
	return nil
}

// follow prepares a view for every page that follows, has installed the last, and is behind.
func (s *Supervisor) follow() (views []int) {
	for _, o := range s.open {
		for _, core := range keys(o.session.follows) {
			if base := s.log.due(o.session, core); base != nil {
				x := viewInput(o.session.actor, true, base.state.now().name(), base.state.name())
				views = append(views, s.give(look, x, Crossing{Session: o.session.name, Base: base.n}))
			}
		}
	}
	return views
}

// show sends views that were prepared and synced.
func (s *Supervisor) show(views []int) error {
	for _, n := range views {
		view := s.log.views[n]
		for _, o := range s.open {
			if o.session == view.session {
				if err := s.send(o.conn, s.log.tell(view)); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// catchUp prepares the views that are due in an entry of their own.
func (s *Supervisor) catchUp() error {
	views := s.follow()
	if err := s.commit(); err != nil {
		return err
	}
	return s.show(views)
}

// report puts the reports that wait in this entry.
func (s *Supervisor) report() {
	reports := s.reports
	s.reports = nil
	for _, n := range reports {
		shown := s.log.at(n)
		f := page(s.log.views[n].session.actor)
		s.add(f)
		s.record(Crossing{F: f.Name, X: shown.X, Z: shown.Z, Session: shown.Session, Delivery: n})
	}
}

// madeOf reads {"value", "parts"?}.
func madeOf(what string, v any) (*Handle, error) {
	made, _ := v.(object)
	parts := []string{}
	if has(made, "value", "parts") {
		var ok bool
		if parts, ok = names(made["parts"]); !ok {
			return nil, fmt.Errorf("the parts of %s are a list of names", what)
		}
	} else if !has(made, "value") {
		return nil, fmt.Errorf(`%s is {"value", "parts"}`, what)
	}
	return newHandle(made["value"], parts...)
}

func (s *Supervisor) act(from *Conn, q object) (answer object, n int, err error) {
	wrong := func(why string, args ...any) (object, int, error) { return nil, 0, fmt.Errorf(why, args...) }
	by, _ := q["by"].(string)
	if !isActor(by) {
		return wrong("by is a text of 1 to 100 characters")
	}
	if !from.actors[by] {
		return wrong("this connection has no session for %s", by)
	}
	if err := s.busy(by); err != nil {
		return nil, 0, err
	}
	core, _ := q["core"].(string)
	id, _ := q["id"].(string)
	name, _ := q["session"].(string)
	delivery, _ := whole(q["delivery"])
	view := s.log.views[delivery]
	if view == nil || view.session.name != name || view.session.actor != by || view.state.core != core {
		return wrong("that is not a view of %s that was prepared for %s in this session", core, by)
	}
	x, err := madeOf("scene", q["scene"])
	if err != nil {
		return nil, 0, err
	}
	scene, err := readScene(x)
	if err != nil {
		return nil, 0, err
	}
	if scene.state != view.state.name() {
		return wrong("the scene has another state than view %d", delivery)
	}
	z, err := madeOf("made", q["made"])
	if err != nil {
		return nil, 0, err
	}
	f := actor(by)
	if n := s.log.acts[id]; n != 0 {
		before := s.log.at(n)
		if before != (Crossing{N: n, F: f.Name, X: x.Name, Z: z.Name, ID: id, Session: name, Delivery: delivery}) {
			return wrong("this id was used for another act")
		}
		return s.log.answer(n), 0, nil
	}
	if s.log.config.cores[core] == "" {
		return wrong("there is no core %q to run", core)
	}
	if err := s.log.waitsFor(scene, id, by, core); err != nil {
		return nil, 0, err
	}
	for _, part := range z.Parts {
		if s.log.handles[part] == nil {
			return wrong("a part is not recorded: %.80q", part)
		}
	}
	// This says that the view was installed, so no report has to.
	s.reports = slices.DeleteFunc(s.reports, func(n int) bool { return n == delivery })
	s.add(nothing, f, x, z)
	return nil, s.record(Crossing{F: f.Name, X: x.Name, Z: z.Name, ID: id, Session: name, Delivery: delivery}), nil
}

// advance carries an action on from crossing n, until it has ended or has to wait for a command.
func (s *Supervisor) advance(n int, from *Conn) error {
	for {
		f, x, err := s.log.next(n)
		if err != nil {
			return err
		}
		if f == nil {
			views := s.follow()
			if err := s.commit(); err != nil {
				return err
			}
			delete(s.cores.spent, s.log.act(n))
			if err := s.answer(s.log.act(n), from); err != nil {
				return err
			}
			return s.show(views)
		}
		switch kind(f) {
		case "core":
			if n, err = s.step(f, x, n); err != nil {
				return err
			}
		case "command":
			s.add(f, x)
			return s.command(s.record(Crossing{F: f.Name, X: x.Name, After: n}), from)
		default:
			n = s.give(f, x, Crossing{After: n})
		}
	}
}

// answer tells whoever asked how an act ended.
func (s *Supervisor) answer(act int, to *Conn) error {
	answer := s.log.answer(act)
	answer["id"] = s.log.at(act).ID
	return s.send(to, answer)
}

// command runs crossing n beside everything else, once that is synced.
func (s *Supervisor) command(n int, from *Conn) error {
	if err := s.commit(); err != nil {
		return err
	}
	act := s.log.act(n)
	by := s.log.by(act)
	s.running[act] = true
	s.waiting[by]++
	f, x := s.log.handles[s.log.at(n).F], s.log.handles[s.log.at(n).X]
	s.file.steps.hit()
	go func() {
		z := runCommand(f, x)
		s.events <- func() error {
			s.file.steps.hit()
			delete(s.running, act)
			s.waiting[by]--
			s.add(z)
			s.record(Crossing{Of: n, Z: z.Name})
			return s.advance(n, from)
		}
	}()
	return s.catchUp() // the act was a report too, and what has begun is not an end
}

// give runs a function that repeats itself, and records it with what c says of the occurrence.
func (s *Supervisor) give(f, x *Handle, c Crossing) int {
	z, err := s.log.run(f, x)
	if err != nil {
		panic(err) // the supervisor gave its own operation something it does not take
	}
	s.add(f, x, z)
	c.F, c.X, c.Z = f.Name, x.Name, z.Name
	return s.record(c)
}

// step has a core run, after crossing n.
func (s *Supervisor) step(core, x *Handle, n int) (int, error) {
	made, err := s.cores.run(s.log.act(n), core, s.log.opened(x))
	if err != nil {
		return 0, err
	}
	s.add(core, x)
	s.add(made...)
	return s.record(Crossing{F: core.Name, X: x.Name, Z: made[len(made)-1].Name, After: n}), nil
}

// add records handles that were not recorded before.
func (s *Supervisor) add(handles ...*Handle) {
	for _, h := range handles {
		if s.log.handles[h.Name] == nil {
			s.log.handles[h.Name] = h
			s.entry.Handles = append(s.entry.Handles, h)
		}
	}
}

// record adds a crossing to the entry. The reports that wait go before the first.
func (s *Supervisor) record(c Crossing) int {
	if len(s.reports) > 0 {
		s.report()
	}
	c.N = len(s.log.crossings) + 1
	if err := s.log.take(c); err != nil {
		panic(err) // it was just made to follow
	}
	s.entry.Crossings = append(s.entry.Crossings, c)
	return c.N
}

// commit makes everything that has happened one line, and syncs it.
func (s *Supervisor) commit() error {
	if len(s.entry.Crossings) == 0 {
		return nil
	}
	s.log.entries++
	s.entry.Seq = s.log.entries
	if err := s.file.write(s.entry.line()); err != nil {
		return err
	}
	s.entry = Entry{}
	return s.file.sync()
}

// send leaves an answer for somebody to read. It does not wait until they do.
func (s *Supervisor) send(to *Conn, answer object) error {
	line, err := encode(answer)
	if err != nil {
		return err
	}
	s.file.steps.hit()
	to.send(append(line, '\n'))
	s.file.steps.hitAfter(func() { to.drained(1) })
	return nil
}
