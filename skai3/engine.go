package main

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"unicode/utf8"

	"skai3/cmd/launcher"
)

// Engine is called serially by the Studio event loop. A failed write or sync
// poisons the instance. Its speculative in-memory state can never be published.
type Engine struct {
	s      *Supervisor
	v      *evidence
	failed error
	joins  map[int]int // active command act -> duplicate answer credits
}

func freshID() string { var b [16]byte; rand.Read(b[:]); return fmt.Sprintf("%x", b) }

func NewEngine(path, by string) (*Engine, error) {
	return NewConfiguredEngine(path, by, "canvas", "", "")
}

func NewConfiguredEngine(path, by, core, coreDir, grantsFile string) (*Engine, error) {
	cores, err := readCores(coreDir)
	if err != nil {
		return nil, err
	}
	return openEngine(path, by, core, grantsFile, cores)
}

func newEngine(path, by string, cores map[string]*Handle) (*Engine, error) {
	return openEngine(path, by, "canvas", "", cores)
}
func openEngine(path, by, core, grantsFile string, cores map[string]*Handle) (*Engine, error) {
	grants, bindings, err := configuration(by, core, grantsFile, cores)
	if err != nil {
		return nil, err
	}
	file, data, err := openFile(path, &Steps{})
	if err != nil {
		return nil, err
	}
	ready := false
	defer func() {
		if !ready {
			file.disk.Close()
		}
	}()
	if !bytes.HasPrefix(data, []byte(headerV2)) && !bytes.HasPrefix([]byte(headerV2), data) {
		return nil, errors.New("expected skai3-log-v2, use a new drawing")
	}
	l, kept, err := readLog(data)
	if err != nil {
		return nil, err
	}
	if err = file.beginVersion(path, data[kept:], headerV2); err != nil {
		return nil, err
	}
	if l.v2 == nil {
		l.v2 = newEvidence()
	}
	s := &Supervisor{log: l, file: file, cores: cores}
	e := &Engine{s: s, v: l.v2}
	drawing := e.Drawing()
	if drawing == "" {
		drawing = freshID()
	}
	sources, commands := object{}, object{}
	for _, name := range keys(cores) {
		s.add(cores[name])
		sources[name] = cores[name].Name
	}
	for _, name := range keys(bindings) {
		s.add(bindings[name])
		commands[name] = bindings[name].Name
	}
	if err = e.fact(configuredBoot(drawing, freshID(), by, core, grantsFile != "", grants, commands, sources)); err != nil {
		return nil, err
	}
	if err = e.commit(); err != nil {
		return nil, err
	}
	e.attachWorker()
	ready = true
	return e, nil
}

func (e *Engine) Drawing() string { return e.v.drawing }
func (e *Engine) Close() error {
	err := errors.Join(e.s.meter.worker.Close(), e.commit(), e.s.file.disk.Close())
	e.failed = errors.New("closed engine")
	return err
}
func (e *Engine) commit() error {
	if e.failed == nil {
		e.failed = e.s.commit()
	}
	return e.failed
}
func (e *Engine) fact(r object) error {
	if e.failed != nil {
		return e.failed
	}
	if err := e.s.log.fact(r); err != nil {
		return err
	}
	e.s.entry.Records = append(e.s.entry.Records, r)
	return nil
}
func (e *Engine) Launch(path string) (string, int, error) {
	if path == "" || !utf8.ValidString(path) {
		return "", 0, errors.New("invalid Studio path")
	}
	if e.failed != nil {
		return "", 0, e.failed
	}
	id := freshID()
	input := e.v.sessionInput(id)
	result := e.s.log.decision(0, input)
	if e.v.policy.access {
		if err := e.fact(e.v.sessionRecord(id)); err != nil {
			return "", 0, err
		}
	}
	e.s.add(authority, input, result)
	e.s.record(Crossing{F: authority.Name, X: input.Name, Z: result.Name})
	if err := e.commit(); err != nil {
		return "", 0, err
	}
	if !e.v.policy.access {
		return "", 0, errors.New(result.str("denied"))
	}
	x := handle(object{"session": id, "boot": e.v.boot, "path": path, "pipes": list{num(3), num(4)}})
	e.s.add(launchStudio, x)
	n := e.s.record(Crossing{F: launchStudio.Name, X: x.Name})
	if err := e.commit(); err != nil {
		return "", 0, err
	}
	return id, n, nil
}
func (e *Engine) Signal(session, signal string) (int, error) {
	b := e.v.live(session)
	if e.failed != nil {
		return 0, e.failed
	}
	if b == nil || signal == "" || !utf8.ValidString(signal) {
		return 0, errors.New("invalid signal")
	}
	x := handle(object{"session": session, "boot": e.v.boot, "signal": signal, "pid": num(b.pid), "launch": num(b.launch)})
	e.s.add(signalStudio, x)
	n := e.s.record(Crossing{F: signalStudio.Name, X: x.Name})
	if err := e.commit(); err != nil {
		return 0, err
	}
	return n, nil
}
func (e *Engine) Outcome(start, pid int, failure string) error {
	if e.failed != nil {
		return e.failed
	}
	l := e.s.log
	if start < 1 || start > len(l.crossings) || l.result[start] != 0 || !isProcess(l.at(start).F) || l.handles[l.at(start).X].str("session") != e.v.active {
		return errors.New("unmatched outcome")
	}
	o := object{"accepted": true}
	if failure != "" {
		o = object{"failure": clean(failure)}
	} else if l.at(start).F == launchStudio.Name {
		if pid <= 0 {
			return errors.New("missing PID")
		}
		o = object{"pid": num(pid)}
	}
	z := handle(o)
	e.s.add(z)
	e.s.record(Crossing{Of: start, Z: z.Name})
	return e.commit()
}

func (e *Engine) Observe(session, kind, detail string) error {
	b := e.v.live(session)
	if b == nil {
		return errors.New("unknown session")
	}
	if err := e.fact(object{"kind": "observation", "session": session, "boot": e.v.boot, "launch": num(b.launch), "event": kind, "detail": clean(detail)}); err != nil {
		return err
	}
	return e.commit()
}

func (e *Engine) Installed(session string, delivery int) error {
	if b := e.v.live(session); b != nil && b.reported[delivery] {
		return e.failed
	}
	return e.fact(object{"kind": "installed", "session": session, "delivery": num(delivery)})
}

func (e *Engine) Prepare(session string) (int, []byte, error) {
	if e.failed != nil {
		return 0, nil, e.failed
	}
	if e.v.live(session) == nil {
		return 0, nil, errors.New("unknown session")
	}
	if err := e.s.meter.worker.Start(); err != nil {
		return 0, nil, err
	}
	view, err := e.s.look(e.v.actor, e.v.core, nil)
	if err != nil {
		return 0, nil, err
	}
	return e.publish(view)
}

// publish fixes the target before syncing and stores only its projection metadata.
func (e *Engine) publish(view object) (int, []byte, error) {
	state := e.s.log.places[e.v.core].now()
	r := e.v.preparation()
	r["target"] = state.name()
	if err := e.fact(r); err != nil {
		e.failed = err
		return 0, nil, err
	}
	delivery, _ := whole(r["delivery"])
	if view == nil {
		view = e.s.log.view(e.v.actor, state)
	}
	for _, key := range []string{"session", "delivery", "projection", "core", "base"} {
		view[key] = r[key]
	}
	view["drawing"], view["by"], view["seq"] = e.Drawing(), e.v.actor, num(state.i)
	history := list{}
	for _, m := range state.states[1 : state.i+1] {
		if m.by == e.v.actor {
			history = append(history, object{"act": num(m.act), "id": e.s.log.at(m.act).ID})
		}
	}
	view["history"] = history
	data, err := encode(view)
	if err != nil {
		e.failed = err
		return 0, nil, err
	}
	if err = e.commit(); err != nil {
		return 0, nil, err
	}
	return delivery, data, nil
}

func (e *Engine) Act(session string, data []byte, outstanding int) (answer []byte, delivery int, view []byte, implicit int, err error) {
	if e.failed != nil {
		err = e.failed
		return
	}
	b := e.v.live(session)
	if b == nil {
		err = errors.New("unknown session")
		return
	}
	value, bad := decodeAct(data)
	req, _ := value.(object)
	id := stringAt(req, "id")
	d, validDelivery := whole(req["delivery"])
	var r reply
	// Only a pipe's live session authenticates the sender. Resolve the
	// gesture's original binding before consulting the drawing-wide ID index.
	original := e.v.sessions[stringAt(req, "session")]
	conflict := false
	if bad == nil {
		fields := []string{"drawing", "session", "delivery", "by", "core", "op", "scene", "id", "made"}
		if _, present := req["dependencies"]; present {
			fields = append(fields, "dependencies")
		}
		if req["drawing"] != e.Drawing() || req["by"] != b.actor || req["core"] != b.core || original == nil || original.actor != b.actor || original.core != b.core || !validDelivery || d < 1 || d > len(original.targets) {
			bad = errors.New("invalid act binding or delivery")
			conflict = true
		} else if !has(req, fields...) || req["op"] != "act" || !validID(id) {
			bad = errors.New("invalid act")
			conflict = true
		} else {
			if err = e.s.meter.worker.Start(); err != nil {
				return
			}
			r, bad = e.s.do(req)
			if bad != nil {
				conflict = original != b || e.s.log.acts[id] != 0 || req["dependencies"] != nil
			}
		}
	}
	if bad != nil {
		r.object = object{"error": clean(bad.Error())}
		if conflict || req == nil {
			r.object["conflict"] = true
		}
		if req == nil && len(data) <= 1<<20 {
			id, _ = idOf(data).(string)
		}
		if !validID(id) {
			id = ""
		}
	} else {
		if original == b {
			implicit = d
			if outstanding == d {
				outstanding = 0
			}
		}
		if r.advance != 0 {
			answer, delivery, view, err = e.advance(session, r.advance, outstanding)
			if err != nil {
				return nil, 0, nil, 0, err
			}
			return
		}
		if n := e.s.log.acts[id]; r.object["unresolved"] != nil {
			if _, running := e.joins[n]; running {
				e.joins[n]++
				return
			}
		}
		if outstanding == 0 {
			delivery, view, err = e.Prepare(session)
			if err != nil {
				return nil, 0, nil, 0, err
			}
		}
	}
	r.object["drawing"], r.object["session"], r.object["delivery"], r.object["id"] = e.Drawing(), session, num(d), id
	answer, err = encode(r.object)
	return
}

// Decode tokens before building objects so repeated keys cannot silently
// replace a session, a scene or part of the gesture. Match v1 number semantics.
func decodeAct(data []byte) (any, error) {
	if len(data) > 1<<20 {
		return nil, errors.New("act too large")
	}
	if !utf8.Valid(data) || loneSurrogate(data) {
		return nil, errors.New("invalid Unicode")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	v, err := actValue(d, 0)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, errors.New("expected one act")
	}
	return v, nil
}

func actValue(d *json.Decoder, depth int) (any, error) {
	token, err := d.Token()
	if err != nil {
		return nil, err
	}
	delimiter, container := token.(json.Delim)
	if !container {
		return exact(token)
	}
	// Two protocol levels wrap the made value.
	if depth >= 66 {
		return nil, errors.New("act nesting exceeds 64 user levels")
	}
	switch delimiter {
	case '{':
		o := object{}
		for d.More() {
			key, err := d.Token()
			if err != nil {
				return nil, err
			}
			name, ok := key.(string)
			if !ok {
				return nil, errors.New("invalid object key")
			}
			if _, exists := o[name]; exists {
				return nil, errors.New("duplicate object key")
			}
			o[name], err = actValue(d, depth+1)
			if err != nil {
				return nil, err
			}
		}
		_, err = d.Token()
		return o, err
	case '[':
		items := list{}
		for d.More() {
			item, err := actValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			items = append(items, item)
		}
		_, err = d.Token()
		return items, err
	}
	return nil, errors.New("unexpected delimiter")
}

func validID(id string) bool {
	if len(id) < 1 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if c < 32 || c > 126 {
			return false
		}
	}
	return true
}

// SuspendCommands hands the launcher a completion queue for this session.
// Only the external process runs concurrently. The serial event loop resumes
// its action at the current prefix, including any intervening writes.
func (e *Engine) SuspendCommands() <-chan launcher.Resume {
	session := e.v.active
	results := make(chan launcher.Resume, 32)
	joins := map[int]int{}
	e.joins = joins
	e.s.suspend = func(n int, f, x *Handle) {
		act := e.s.log.act(n)
		if _, ok := joins[act]; !ok {
			joins[act] = 0
		}
		go func() {
			z := runCommand(f, x)
			results <- func(outstanding int) ([]byte, int, []byte, error) {
				if e.failed != nil {
					return nil, 0, nil, e.failed
				}
				s := e.s
				if e.v.live(session) == nil || s.log.result[n] != 0 {
					return nil, 0, nil, errors.New("stale command outcome")
				}
				s.add(z)
				s.record(Crossing{Of: n, Z: z.Name})
				answer, d, view, err := e.advance(session, n, outstanding)
				if err == nil && answer != nil {
					// Each duplicate already reserved a credit. Deliver its answer
					// after the same durable completion, without another view.
					for range joins[act] {
						results <- func(int) ([]byte, int, []byte, error) { return answer, 0, nil, e.failed }
					}
					delete(joins, act)
				}
				return answer, d, view, err
			}
		}()
	}
	return results
}

// An initial act and a resumed command share one publication boundary.
// A suspended action has already synced its command intent, but has no answer yet.
func (e *Engine) advance(session string, n, outstanding int) ([]byte, int, []byte, error) {
	act, err := e.s.execute(n)
	if err != nil {
		e.failed = err
		return nil, 0, nil, err
	}
	if act == 0 {
		return nil, 0, nil, nil
	}
	c := e.s.log.at(act)
	reply := e.s.log.answer(act)
	reply["drawing"], reply["session"], reply["delivery"], reply["id"] = e.Drawing(), session, num(c.Delivery), c.ID
	var delivery int
	var view []byte
	if outstanding != 0 {
		err = e.commit()
	} else if len(e.s.entry.Crossings) == 0 {
		delivery, view, err = e.Prepare(session)
	} else {
		delivery, view, err = e.publish(nil)
	}
	if err != nil {
		return nil, 0, nil, err
	}
	data, err := encode(reply)
	return data, delivery, view, err
}
