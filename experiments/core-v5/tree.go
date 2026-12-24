package skai

import (
	"cmp"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// tree is one request while it runs: the instance it arrived at and every
// instance reached from there. steps is all it has done so far. Nothing else
// is provisional, so undoing work is cutting steps short, and committing is
// writing them down.
type tree struct {
	id, digest string
	handle     string
	root, op   string
	args       Raw
	view       []Seen // nil if none was asked for

	steps   []Step
	touched []string // instances whose cores ran, in order
	holds   []string
	flush   bool
}

// dispatch answers a retry from its commit, and runs anything else.
func (s *Supervisor) dispatch(id string, args Raw) {
	content, _ := canonical(args)
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	if x := s.requests[id]; x != nil {
		switch {
		case x.digest != digest:
			s.deny(id, "dispatch", errors.New("this id was used for a different request"))
		case x.reply == nil:
			x.owed++
		default:
			s.answer(id, x)
		}
		return
	}
	t, err := s.route(args)
	if err != nil {
		s.deny(id, "dispatch", err)
		return
	}
	t.id, t.digest = id, digest
	s.requests[id] = &Request{digest: digest, owed: 1}
	s.admit(t)
}

func (s *Supervisor) route(args Raw) (*tree, error) {
	m, err := fields(args, "target", "op", "args", "view")
	if err != nil {
		return nil, err
	}
	t := &tree{root: text(m["target"]), op: text(m["op"]), args: orNull(m["args"])}
	inst := s.visible(t.root)
	if inst == nil {
		return nil, errors.New("no such target")
	}
	program := find(s.programs, inst.program)
	if program == nil || !program.offers(t.op) {
		return nil, errors.New("unknown operation")
	}
	if program.LeavesSkai {
		return nil, errors.New("this program leaves Skai, so only a program can start it")
	}
	if m["view"] != nil {
		names, err := viewNames(m["view"])
		if err != nil {
			return nil, err
		}
		t.view = []Seen{}
		for _, name := range names {
			inst := s.visible(name)
			if inst == nil {
				return nil, fmt.Errorf("cannot view %q", name)
			}
			t.view = append(t.view, Seen{name, name, len(inst.changes)})
		}
	}
	return t, nil
}

// visible finds an instance the host may reach.
func (s *Supervisor) visible(path string) *Instance {
	if !s.mounted[topName(path)] {
		return nil
	}
	return s.instances[path]
}

func (s *Supervisor) admit(t *tree) {
	t.handle = newHandle()
	s.working.Add(1)
	s.queue = append(s.queue, t)
	s.schedule()
}

// schedule starts every waiting request that can have all the instances it
// could possibly reach. Bindings are acyclic, but taking instances one by one
// could still deadlock: two requests may reach the same two in either order.
// Requests that want the same instance run in the order they arrived.
func (s *Supervisor) schedule() {
	wanted := map[string]bool{}
	var waiting []*tree
	for _, t := range s.queue {
		reach := s.reach(t.root, nil)
		ready := true
		for _, path := range reach {
			ready = ready && !s.held[path] && !wanted[path]
		}
		if !ready {
			for _, path := range reach {
				wanted[path] = true
			}
			waiting = append(waiting, t)
			continue
		}
		s.hold(t, reach...)
		go s.run(t)
	}
	s.queue = waiting
}

func (s *Supervisor) hold(t *tree, paths ...string) {
	t.holds = append(t.holds, paths...)
	for _, path := range paths {
		s.held[path] = true
	}
}

// reach lists path and what its core could call. Native programs are left out:
// they have no state to protect, and many trees may share one.
func (s *Supervisor) reach(path string, found []string) []string {
	inst := s.instances[path]
	program := find(s.programs, inst.program)
	if program == nil || program.Run != nil || slices.Contains(found, path) {
		return found
	}
	found = append(found, path)
	for _, name := range inst.children {
		found = s.reach(path+"/"+name, found)
	}
	for _, bound := range inst.with {
		found = s.reach(bound, found)
	}
	return found
}

func (s *Supervisor) run(t *tree) {
	defer s.working.Done()
	s.mu.Lock()
	defer s.mu.Unlock()
	program := find(s.programs, s.instances[t.root].program)
	var value Raw
	err := errors.New("its program is not installed")
	if program != nil {
		value, err = s.call(t, program, t.root, t.op, t.args, s.look(t, t.view))
	}
	if err == nil {
		s.commit(t, program, value)
	} else {
		s.discard(t, 0, 0)
		s.abandon(t, err)
	}
	for _, path := range t.holds {
		delete(s.held, path)
	}
	s.schedule()
}

// abandon ends a request that leaves no trace, so a retry runs it again.
func (s *Supervisor) abandon(t *tree, err error) {
	x := s.requests[t.id]
	delete(s.requests, t.id)
	if s.starts[t.id] != nil {
		s.report("could not deliver a result to %s, trying again on the next open: %v", t.root, err)
	}
	body := newBody("supervisor/error@1", []string{t.handle}, failed(err.Error()))
	for ; x.owed > 0; x.owed-- {
		s.reply(t.id, "dispatch", false, body)
	}
}

// commit records everything the request did and its reply in one record.
func (s *Supervisor) commit(t *tree, program *Program, value Raw) {
	dependencies := []string{t.handle}
	if t.view != nil {
		dependencies = nil
		for _, v := range s.look(t, t.view) {
			for _, c := range v.Changes {
				dependencies = append(dependencies, c.Handle)
			}
		}
	}
	body := newBody(program.producer(t.op), dependencies, value)
	starts := false
	for _, step := range t.steps {
		if step.Start != nil {
			starts = true
			for i, v := range step.Start.View {
				step.Start.View[i].Revision = len(s.see(t, v.Instance).changes)
			}
		}
	}
	s.record(Record{Kind: kindCommit, ID: t.id, Digest: t.digest, Handle: t.handle, Steps: t.steps, Reply: &body})
	if t.flush || starts {
		s.flush()
	}
	x := s.requests[t.id]
	for ; x.owed > 0; x.owed-- {
		s.answer(t.id, x)
	}
	s.announce(t, x)
	if starts {
		for i := range t.steps {
			if st := s.starts[fmt.Sprintf("%s#%d", t.handle, i)]; st != nil {
				s.launch(st)
			}
		}
	}
}

func (s *Supervisor) answer(id string, x *Request) {
	s.reply(id, "dispatch", x.seq <= s.journal.flushed, *x.reply)
}

// announce tells the host which mounted instances now look different.
func (s *Supervisor) announce(t *tree, x *Request) {
	changed := map[string]map[string]int{}
	var names []string
	for _, step := range t.steps {
		top := topName(step.Instance)
		if step.Start != nil || !s.mounted[top] {
			continue
		}
		if changed[top] == nil {
			changed[top] = map[string]int{}
			names = append(names, top)
		}
		changed[top][step.Instance] = len(s.instances[step.Instance].changes)
	}
	for _, name := range names {
		s.send(struct {
			Op        string         `json:"op"`
			Name      string         `json:"name"`
			Revisions map[string]int `json:"revisions"`
			Saved     bool           `json:"saved"`
		}{"changed", name, changed[name], x.seq <= s.journal.flushed})
	}
}

// call runs one operation of one instance to its reply. An error ends the
// whole tree. A reply of failed undoes this call and everything below it.
func (s *Supervisor) call(t *tree, program *Program, path, op string, args Raw, view []View) (value Raw, err error) {
	if program.Run != nil {
		s.waiting(func() { value = encode(program.Run(op, args, view)) })
		return value, nil
	}
	steps, touched := len(t.steps), len(t.touched)
	t.touched = append(t.touched, path)
	request := Object{"kind": "request", "op": op, "handle": t.handle, "value": args}
	if view != nil {
		request["view"] = view
	}
	reply, err := s.converse(t, program, path, request)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	undone := text(member(reply.Reply, "status")) == "failed"
	if undone {
		s.discard(t, steps, touched)
	}
	if reply.Flush && (!undone || path == t.root) {
		t.flush = true
	}
	return reply.Reply, nil
}

// discard undoes everything after a point in the tree. The cores involved have
// moved on, so they are restored before they are next used.
func (s *Supervisor) discard(t *tree, steps, touched int) {
	for _, path := range t.touched[touched:] {
		if p := s.processes[path]; p != nil {
			p.current = false
		}
	}
	for _, step := range t.steps[steps:] {
		if step.Program != "" {
			s.stop(step.Instance) // the name may next go to another program
		}
	}
	t.touched, t.steps = t.touched[:touched], t.steps[:steps]
}

func (s *Supervisor) stop(path string) {
	if p := s.processes[path]; p != nil {
		p.stop()
		delete(s.processes, path)
	}
}

// see is an instance as the tree sees it, or nil. A nil tree sees only what
// is committed.
func (s *Supervisor) see(t *tree, path string) *Instance {
	var seen Instance
	inst := s.instances[path]
	if inst != nil {
		seen = *inst
		seen.changes, seen.children = slices.Clip(seen.changes), slices.Clip(seen.children)
	}
	found := inst != nil
	if t != nil {
		for _, step := range t.steps {
			switch {
			case step.Program != "" && step.Instance == path:
				seen, found = Instance{program: step.Program}, true
			case step.Program != "" && ownerOf(step.Instance) == path:
				seen.children = append(seen.children, localName(step.Instance))
			case step.Program == "" && step.Start == nil && step.Instance == path:
				seen.changes = append(seen.changes, Change{t.handle, step.Value})
			}
		}
	}
	if !found {
		return nil
	}
	return &seen
}

func (s *Supervisor) look(t *tree, view []Seen) []View {
	if view == nil {
		return nil
	}
	views := []View{}
	for _, v := range view {
		inst := s.see(t, v.Instance)
		views = append(views, View{v.Name, inst.program, v.Revision, append([]Change{}, inst.changes[:v.Revision]...)})
	}
	return views
}

// waiting releases the lock while f blocks on a program.
func (s *Supervisor) waiting(f func()) {
	s.steps.hit()
	s.mu.Unlock()
	f()
	s.mu.Lock()
	s.steps.hit()
}

func (s *Supervisor) exchange(path string, event Object) (effects []effect, err error) {
	p := s.processes[path]
	s.waiting(func() { err = p.send(event) })
	if err == nil {
		s.waiting(func() { effects, err = p.receive() })
	}
	if err != nil {
		s.stop(path)
	}
	return effects, err
}

func (s *Supervisor) restore(t *tree, program *Program, path string) error {
	if s.processes[path] == nil {
		p, err := startProcess(program)
		if err != nil {
			return err
		}
		s.processes[path] = p
	}
	if s.processes[path].current {
		return nil
	}
	inst := s.see(t, path)
	children := []Object{}
	for _, name := range inst.children {
		children = append(children, Object{"name": name, "program": s.see(t, path+"/"+name).program})
	}
	effects, err := s.exchange(path, Object{
		"kind": "restore", "revision": len(inst.changes),
		"changes": append([]Change{}, inst.changes...), "children": children,
	})
	if err != nil {
		return err
	}
	if len(effects) > 0 {
		s.stop(path)
		return errors.New("a restore cannot have effects")
	}
	s.processes[path].current = true
	return nil
}

// converse feeds a core its request and the results of its calls. The request
// ends when nothing is outstanding, which is also when a missing or second
// reply can be told for certain.
func (s *Supervisor) converse(t *tree, program *Program, path string, request Object) (reply effect, err error) {
	if err = s.restore(t, program, path); err != nil {
		return reply, err
	}
	for events := []Object{request}; len(events) > 0; events = events[1:] {
		effects, err := s.exchange(path, events[0])
		if err != nil {
			return reply, err
		}
		for _, e := range effects {
			switch {
			case e.Call != nil:
				value, err := s.perform(t, program, path, *e.Call)
				if err != nil {
					return reply, err
				}
				events = append(events, Object{"kind": "result", "ref": e.Ref, "value": value})
			case e.Start != nil:
				if err := s.plan(t, program, path, *e.Start, e.Then); err != nil {
					return reply, fmt.Errorf("bad start: %w", err)
				}
			case reply.Reply != nil:
				return reply, errors.New("the program replied twice")
			default:
				reply = e
			}
		}
	}
	if reply.Reply == nil {
		return reply, errors.New("the program never replied")
	}
	return reply, nil
}

// perform does one thing a core asked for. Refusals go back to the core as a
// value. Only a failure below is an error.
func (s *Supervisor) perform(t *tree, program *Program, path string, c call) (Raw, error) {
	c.Args = orNull(c.Args)
	switch {
	case c.Target == "" && c.Op == "create":
		return s.create(t, program, path, c.Args), nil
	case c.Target == self && c.Op == "persist":
		m, err := fields(c.Args, "change")
		if err != nil || m["change"] == nil {
			return failed("persist takes a change"), nil
		}
		t.steps = append(t.steps, Step{Instance: path, Value: m["change"]})
		return encode(Object{"revision": len(s.see(t, path).changes)}), nil
	}
	target := s.resolve(t, program, path, c.Target)
	if target == "" {
		return denied(fmt.Sprintf("no target %q", c.Target)), nil
	}
	inst := s.see(t, target)
	if c.Op == "read" && (target == path || ownerOf(target) == path) {
		return encode(Object{"revision": len(inst.changes), "changes": append([]Change{}, inst.changes...)}), nil
	}
	callee := find(s.programs, inst.program)
	if target == path || callee == nil || !callee.offers(c.Op) {
		return denied("unknown operation"), nil
	}
	if callee.LeavesSkai {
		return denied("this program leaves Skai, so it must be started"), nil
	}
	view, err := s.localView(t, path, c.View)
	if err != nil {
		return denied(err.Error()), nil
	}
	return s.call(t, callee, target, c.Op, c.Args, s.look(t, view))
}

// resolve turns a core's local name into a path, or "".
func (s *Supervisor) resolve(t *tree, program *Program, path, local string) string {
	inst := s.see(t, path)
	switch {
	case local == self:
		return path
	case slices.Contains(inst.children, local):
		return path + "/" + local
	case program.Needs[local] != "":
		return inst.with[local]
	}
	return ""
}

func (s *Supervisor) localView(t *tree, path string, names []string) ([]Seen, error) {
	if names == nil {
		return nil, nil
	}
	view := []Seen{}
	for _, name := range names {
		target := path
		if name != self {
			target = path + "/" + name
		}
		inst := s.see(t, target)
		if inst == nil || strings.Contains(name, "/") {
			return nil, fmt.Errorf("cannot view %q", name)
		}
		view = append(view, Seen{name, target, len(inst.changes)})
	}
	return view, nil
}

func (s *Supervisor) create(t *tree, program *Program, path string, args Raw) Raw {
	m, err := fields(args, "name", "program")
	name, child := text(m["name"]), find(s.programs, text(m["program"]))
	switch {
	case err != nil:
		return failed(err.Error())
	case child == nil || !slices.Contains(program.Creates, child.Name):
		return denied("this program may not create that")
	case len(child.Needs) > 0:
		return denied("a child cannot be bound to what it needs")
	case !namePattern.MatchString(name):
		return failed("unusable instance name")
	case s.resolve(t, program, path, name) != "" || program.Needs[name] != "":
		return failed(fmt.Sprintf("the name %q is taken", name))
	}
	t.steps = append(t.steps, Step{Instance: path + "/" + name, Program: child.Name})
	s.hold(t, path+"/"+name)
	return encode(Object{"status": "created"})
}

// plan adds a start to the tree. There is no result to carry a refusal, so a
// bad start fails the request.
func (s *Supervisor) plan(t *tree, program *Program, path string, c call, then string) error {
	target := s.resolve(t, program, path, c.Target)
	if target == "" || target == path {
		return fmt.Errorf("no target %q", c.Target)
	}
	callee := find(s.programs, s.see(t, target).program)
	switch {
	case callee == nil || !callee.offers(c.Op):
		return errors.New("unknown operation")
	case callee.Run == nil:
		return errors.New("a program with state must be called, not started")
	case !slices.Contains(program.Internal, then):
		return fmt.Errorf("%q is not an internal operation", then)
	}
	view, err := s.localView(t, path, c.View)
	if err != nil {
		return err
	}
	t.steps = append(t.steps, Step{Instance: path, Start: &Start{Target: target, Op: c.Op, Args: orNull(c.Args), Then: then, View: view}})
	return nil
}

// launch does outside work. Its commit has been flushed, and serves as the
// record that it was sent.
func (s *Supervisor) launch(st *started) {
	s.working.Add(1)
	go func() {
		defer s.working.Done()
		s.mu.Lock()
		defer s.mu.Unlock()
		program, view := find(s.programs, s.instances[st.Target].program), s.look(nil, st.View)
		var value Raw
		s.waiting(func() { value = encode(program.Run(st.Op, st.Args, view)) })
		s.record(Record{Kind: kindResult, Start: st.key, Value: value})
		s.flush()
		s.deliver(st, value)
	}()
}

// deliver hands a result to whoever asked, as a request like any other. Using
// the start's key as its id makes its commit the proof of delivery.
func (s *Supervisor) deliver(st *started, result Raw) {
	s.requests[st.key] = &Request{}
	s.admit(&tree{
		id: st.key, root: st.owner, op: st.Then,
		args: encode(Object{"start": st.handle, "result": result}),
	})
}

// resume picks up starts an earlier process left. A start is sent only after a
// flush covers it, so one beyond the last flush was certainly never sent. Any
// other without a result may have been, and is not risked again.
func (s *Supervisor) resume(flushed int) {
	var left []*started
	for _, st := range s.starts {
		left = append(left, st)
	}
	slices.SortFunc(left, func(a, b *started) int { return cmp.Or(cmp.Compare(a.seq, b.seq), strings.Compare(a.key, b.key)) })
	for _, st := range left {
		switch {
		case st.result != nil:
			s.deliver(st, st.result)
		case st.seq > flushed && find(s.programs, s.instances[st.Target].program) != nil:
			s.launch(st)
		default:
			s.deliver(st, interrupted)
		}
	}
}

var interrupted = encode(Object{"status": "interrupted"})
