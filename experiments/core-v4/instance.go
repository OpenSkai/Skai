package skai

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
)

func (s *Supervisor) enqueue(j job) {
	inst := j.instance
	inst.queue = append(inst.queue, j)
	if !inst.busy {
		inst.busy = true
		s.working.Add(1)
		go s.serve(inst)
	}
}

// serve works through one instance's queue, one request at a time.
func (s *Supervisor) serve(inst *Instance) {
	defer s.working.Done()
	s.mu.Lock()
	defer s.mu.Unlock()
	for len(inst.queue) > 0 {
		j := inst.queue[0]
		inst.queue = inst.queue[1:]
		if j.program.Run != nil {
			s.runNative(j)
		} else {
			s.runCore(j)
		}
	}
	inst.busy = false
	if inst.mounted == nil {
		inst.stop()
	}
}

func (inst *Instance) stop() {
	if inst.process != nil {
		inst.process.stop()
		inst.process = nil
	}
}

// waiting releases the lock while f blocks on a program.
func (s *Supervisor) waiting(f func()) {
	s.steps.hit()
	s.mu.Unlock()
	f()
	s.mu.Lock()
	s.steps.hit()
}

func (s *Supervisor) runNative(j job) {
	x := j.request
	view, dependencies, needs := View{}, []string{x.handle}, x.seq
	if x.viewed != nil {
		// The answer is about these changes and nothing else.
		dependencies, needs = nil, 0
		view.Revision = x.viewedAt
		for _, c := range x.viewed.changes[:x.viewedAt] {
			view.Handles = append(view.Handles, c.Handle)
			view.Values = append(view.Values, c.Value)
			needs = c.seq
		}
		dependencies = view.Handles
	}
	s.finish(x, j.program.producer(j.op), dependencies, needs, s.invoke(x, j.program, j.op, j.args, view))
}

// invoke runs a native program for the host or for a core. Work that leaves
// Skai is logged before and after, and never sent twice for one request. The
// caller must flush before passing an outside answer on.
func (s *Supervisor) invoke(x *Request, p *Program, op string, args Raw, view View) (value Raw) {
	run := func() { value = encode(p.Run(op, args, view)) }
	if !p.LeavesSkai {
		s.waiting(run)
		return value
	}
	call := encode(Object{"target": p.Name, "op": op, "args": args})
	n := x.asked
	x.asked++
	if n < len(x.answers) {
		// An earlier process got this far. If the core now asks something
		// else, the old answer does not fit and a new call is not allowed.
		if !same(Raw(x.calls[n]), call) {
			return interrupted
		}
		return x.answers[n]
	}
	s.record(Record{Kind: kindCall, ID: x.id, Args: call})
	s.flush()
	s.waiting(run)
	s.record(Record{Kind: kindAnswer, ID: x.id, Value: value})
	return value
}

func (s *Supervisor) runCore(j job) {
	x, inst := j.request, j.instance
	value, err := s.converse(j)
	if err != nil {
		// Whatever state the core is in, the journal has a better one.
		inst.stop()
		value = failed(err.Error())
	}
	// A core's state can reflect every change in its instance.
	s.finish(x, j.program.producer(j.op), []string{x.handle}, max(x.seq, inst.last), value)
}

// converse feeds a core its request and the results of its calls. The request
// ends when nothing is outstanding, which is also when a missing or second
// reply can be told for certain.
func (s *Supervisor) converse(j job) (reply Raw, err error) {
	x, inst := j.request, j.instance
	if inst.process == nil {
		if inst.process, err = startProcess(j.program); err != nil {
			return nil, err
		}
		restore := Object{"kind": "restore", "revision": len(inst.changes), "changes": append([]Change{}, inst.changes...)}
		effects, err := s.exchange(inst.process, restore)
		if err != nil {
			return nil, err
		}
		if len(effects) > 0 {
			return nil, errors.New("a restore cannot have effects")
		}
	}
	events := []Object{{"kind": "request", "op": j.op, "handle": x.handle, "value": j.args}}
	for len(events) > 0 {
		effects, err := s.exchange(inst.process, events[0])
		if err != nil {
			return nil, err
		}
		events = events[1:]
		for _, e := range effects {
			if e.Reply == nil {
				events = append(events, Object{"kind": "result", "id": e.ID, "value": s.call(j, e)})
			} else if reply == nil {
				reply = e.Reply
			} else {
				return nil, errors.New("the program replied twice")
			}
		}
	}
	if reply == nil {
		return nil, errors.New("the program never replied")
	}
	return reply, nil
}

func (s *Supervisor) exchange(p *process, event Object) (effects []effect, err error) {
	s.waiting(func() { err = p.send(event) })
	if err != nil {
		return nil, fmt.Errorf("the program is gone: %w", err)
	}
	s.waiting(func() { effects, err = p.receive() })
	return effects, err
}

// call performs one thing a core asked for.
func (s *Supervisor) call(j job, e effect) Raw {
	if e.Args == nil {
		e.Args = Raw("null")
	}
	if e.Target == "" {
		if e.Op != "flush" {
			return denied("unknown operation")
		}
		s.flush()
		return encode(Object{"status": "flushed"})
	}
	if !slices.Contains(j.program.Needs, e.Target) {
		return denied(fmt.Sprintf("%q is not in this program's needs", e.Target))
	}
	if e.Target == storage {
		if e.Op != "persist" {
			return denied("unknown operation")
		}
		return s.persist(j.request, j.instance, e.Args)
	}
	p := find(s.programs, e.Target)
	if p == nil {
		return denied("no such program")
	}
	if p.Run == nil {
		return denied("a program with its own state can only be reached through the host")
	}
	if !slices.Contains(p.Operations, e.Op) {
		return denied("unknown operation")
	}
	if member(e.Args, "view") != nil {
		return denied("a program cannot name another instance")
	}
	value := s.invoke(j.request, p, e.Op, e.Args, View{})
	if p.LeavesSkai {
		s.flush()
	}
	return value
}

func (s *Supervisor) persist(x *Request, inst *Instance, args Raw) Raw {
	m, err := fields(args, "base", "change")
	var base *int
	if err != nil || json.Unmarshal(m["base"], &base) != nil || base == nil || m["change"] == nil {
		return failed("persist takes a base and a change")
	}
	if x.revision > 0 {
		return failed("this request already recorded a change")
	}
	if *base != len(inst.changes) {
		return failed(fmt.Sprintf("the base is %d but the revision is %d", *base, len(inst.changes)))
	}
	s.record(Record{Kind: kindChange, ID: x.id, Instance: inst.name, Revision: *base + 1, Value: m["change"]})
	return encode(Object{"status": "accepted", "revision": x.revision})
}
