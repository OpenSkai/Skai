package first

import (
	"errors"
	"fmt"
	"slices"
	"unicode/utf8"
)

var errReuse = errors.New("different request for the same actor and ID")

// Do reserves one identity through both turns. A duplicate waits for the
// caller responsible for the effect even when a durable intent already exists.
func (s *Store) Do(q Request) (Reply, error) {
	if q.ID == "" || q.Actor == "" || q.Core == "" || q.Body == "" ||
		!utf8.ValidString(q.ID) || !utf8.ValidString(q.Actor) || !utf8.ValidString(q.Core) {
		return Reply{}, errors.New("invalid request")
	}
	var h H
	if h.UnmarshalJSON([]byte(q.Body)) != nil || h == "" {
		return Reply{}, errors.New("invalid body")
	}
	q.Keys = slices.Clone(q.Keys)
	for _, k := range q.Keys {
		if k == "" || !utf8.ValidString(k) {
			return Reply{}, errors.New("invalid key")
		}
	}

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return Reply{}, errClosed
	}
	if s.failed != nil {
		err := s.failed
		s.mu.Unlock()
		return Reply{}, err
	}
	if q.Frame < 0 || q.Frame > len(s.log) {
		s.mu.Unlock()
		return Reply{}, errors.New("invalid frame")
	}
	if old := s.running[q.key()]; old != nil {
		s.mu.Unlock()
		if !old.request.same(q) {
			return Reply{}, errReuse
		}
		<-old.done
		return old.reply, old.err
	}
	if seq := s.replies[q.key()]; seq > 0 {
		b := s.log[seq-1]
		s.mu.Unlock()
		if !b.Request.same(q) {
			return Reply{}, errReuse
		}
		return b.Reply, nil
	}

	c := &call{request: q, done: make(chan struct{})}
	s.running[q.key()] = c
	s.active.Add(1)
	in := Input{Actor: q.Actor, Body: q.Body}
	for _, key := range q.Keys {
		in.Cells = append(in.Cells, s.cell(key, q.Frame))
	}
	s.mu.Unlock()

	c.reply, c.err = s.run(q, in)
	s.mu.Lock()
	delete(s.running, q.key())
	close(c.done)
	s.mu.Unlock()
	s.active.Done()
	return c.reply, c.err
}

// The deterministic definition includes this panic boundary.
func reduce(core Core, input H) (output H) {
	defer func() {
		if p := recover(); p != nil {
			output = New(Output{Failure: fmt.Sprint("panic: ", p)})
		}
	}()
	output = core(input)
	if output == "" {
		return New(Output{Failure: "missing output"})
	}
	return output
}

func perform(effect Effect, arg H) (result H) {
	defer func() { recover() }() // panic or absent result leaves the intent unresolved
	return effect(arg)
}

func (s *Store) run(q Request, in Input) (Reply, error) {
	var intent crossing
	for {
		input := New(in)
		var output H
		out := Output{Failure: "unknown core"}
		if core := s.cfg.Cores[q.Core]; core != nil {
			output = reduce(core, input)
			out = Output{}
			if output.Value(&out) != nil {
				out = Output{Failure: "invalid output"}
			}
		}
		var effect Effect
		if out.Effect != "" && out.Failure == "" && in.Result == "" && len(out.Writes) == 0 && out.Arg != "" {
			if s.cfg.Allow != nil && s.cfg.Allow(q.Actor, out.Effect) {
				effect = s.cfg.Effects[out.Effect]
			}
		}
		b, err := s.publish(q, in, input, output, out, intent, effect != nil)
		if err != nil {
			return Reply{}, err
		}
		if b.Reply.Status != "uncertain" {
			return b.Reply, nil
		}
		intent = b.last()
		s.hook("before-effect")
		in.Result = perform(effect, out.Arg)
		s.hook("after-effect")
		if in.Result == "" {
			return b.Reply, nil
		}
	}
}

func (b *batch) cross(fn, input, output H, deps ...int) {
	n := b.last().N + 1
	b.Crossings = append(b.Crossings, crossing{N: n, Fn: fn, Input: input, Output: output, Deps: deps})
}

// Only numbering, revision validation and durable publication are serialized.
// A continuation uses exactly the original cells plus the new observation.
func (s *Store) publish(q Request, in Input, input, output H, out Output, intent crossing, allowed bool) (batch, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	seq := len(s.log) + 1
	n := 1
	if seq > 1 {
		n = s.log[seq-2].last().N + 1
	}
	first := crossing{N: n, Fn: New("actor/" + q.Actor), Input: New(q.Frame), Output: q.Body}
	if intent.N > 0 {
		first = crossing{N: n, Fn: intent.Fn, Input: intent.Input, Output: in.Result, Of: intent.N, Deps: []int{intent.N}}
	}
	b := batch{Seq: seq, Request: q, Crossings: []crossing{first}}
	deps := []int{n}
	var conflicts []int
	declared := make(map[string]Cell, len(in.Cells))
	for _, old := range in.Cells {
		declared[old.Key] = old
		if old.Rev > 0 {
			deps = append(deps, s.log[old.Rev-1].last().N)
		}
		now := s.cell(old.Key, seq-1)
		if now.Rev != old.Rev {
			conflicts = append(conflicts, s.log[now.Rev-1].last().N)
		}
	}
	if output != "" {
		b.cross(New("core/"+q.Core), input, output, deps...)
	}

	reply := Reply{Seq: seq, Status: "ok", Data: out.Reply}
	var writes map[string]H
	switch {
	case len(conflicts) > 0:
		reply.Status, reply.Data = "conflict", in.Result
	case out.Failure != "":
		reply.Status, reply.Data = "failed", New(out.Failure)
	case out.Effect != "":
		switch {
		case intent.N > 0 || len(out.Writes) != 0 || out.Arg == "":
			reply.Status = "failed"
		case !allowed:
			reply.Status = "forbidden"
		default:
			b.Reply = Reply{Seq: seq, Status: "uncertain"}
			b.cross(New("effect/"+out.Effect), out.Arg, "", b.last().N)
			return b, s.append(b)
		}
	default:
		for key := range out.Writes {
			old, ok := declared[key]
			if !ok || old.Data != "" && old.Owner != q.Actor {
				reply.Status = "forbidden"
				break
			}
		}
		if reply.Status == "ok" {
			writes = out.Writes
		}
	}
	b.Reply = reply
	b.cross(New("publish"), New(q, output), New(publication{reply, writes}), append([]int{b.last().N}, conflicts...)...)
	return b, s.append(b)
}
