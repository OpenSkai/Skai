// Package run implements deterministic transitions. Only an acknowledged
// proposal becomes visible. Other branches can advance during external work.
package run

import (
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"

	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/node"
	"skyra/system/kernel/process"
)

type Phase string

const (
	Pending  Phase = "pending"
	Ready    Phase = "ready"
	Result   Phase = "result"
	Internal Phase = "internal"
)

type Key struct {
	Run         string
	Transaction int
	Phase       Phase
}
type Session struct{ ID, Directory, System, Model, Effort string }
type Exchange struct{ Delta, Reply string }
type Conversation struct {
	Session Session
	Context []Exchange
}
type Execute struct {
	Operation, Directory, Path, Value, System string
	FD                                        int
	Conversation                              Conversation
}
type Deliver struct {
	Status process.Status
	Reply  string
}
type Work struct {
	Frame   int
	Execute *Execute
	Deliver *Deliver
}
type Observation struct {
	Outcome process.Outcome
	Session Session
}
type Response struct {
	Key         Key
	Observation *Observation
	Failure     string
}
type Start struct {
	ID, Input string
	Authority capabilities.Authority
}
type Message struct {
	Endpoint, Value string
	Sender          int
}
type Event struct {
	Start    *Start
	Message  *Message
	Response *Response
	Tick     bool
	Cancel   bool
}

// Format 3 records every file operation, including cd and Studio's
// composite tools, as a descriptor, a relative path and the resolved
// workspace path. Replay rejects earlier records as mismatches.
const Format = 3

type Record struct {
	Format      int
	Key         Key
	Event       Event
	Intent      *Work
	StateDigest string
	Snapshot    *node.Program
}
type Effect struct {
	Key     Key
	Commit  *Record
	Execute *Execute
	Deliver *Deliver
}
type Proposal struct {
	Record Record
	Next   *Run
}
type Run struct {
	ID, Program     string
	Authority       capabilities.Authority
	Sequence, Steps int
	Processes       map[int]*process.Process
	Frames          map[int]*process.Frame
	Runnable        []int
	Receivers       []int
	Messages        []Message
	Outstanding     map[int]Work
	Conversations   map[int]Conversation
	Barrier         *Proposal
	Complete        bool
	Result          process.Outcome
}

func clone[T any](v T) T {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var copy T
	if err = json.Unmarshal(b, &copy); err != nil {
		panic(err)
	}
	return copy
}

var ErrBlocked = errors.New("no runnable frame")
var ErrResponse = errors.New("unexpected response")

// Interpreter is a deterministic image ABI. Implementations may inspect only
// pinned inputs and the transcript and must yield at the next effect.
type Interpreter interface {
	Resume(source, directory string, frame process.Frame, steps int) (process.End, error)
}
type Machine struct{ Interpreter Interpreter }

func Step(p node.Program, r Run, e Event) (Run, []Effect, error) {
	return Machine{}.Step(p, r, e)
}
func (m Machine) Step(p node.Program, r Run, e Event) (Run, []Effect, error) {
	fail := func(err error) (Run, []Effect, error) { return r, nil, err }
	if r.ID != "" && r.Program != node.Digest(p) {
		return fail(errors.New("program changed"))
	}
	kinds := 0
	for _, ok := range []bool{e.Cancel, e.Tick, e.Start != nil, e.Response != nil, e.Message != nil} {
		if ok {
			kinds++
		}
	}
	if kinds != 1 {
		return fail(errors.New("expected one event"))
	}
	if b := r.Barrier; b != nil {
		if b.Next.Program != node.Digest(p) {
			return fail(errors.New("program changed during commit"))
		}
		a := e.Response
		if a == nil || a.Key != b.Record.Key || a.Observation != nil {
			return fail(ErrResponse)
		}
		if a.Failure != "" {
			return fail(fmt.Errorf("journal failure: %s", a.Failure))
		}
		next := clone(*b.Next)
		if a.Key.Phase != Pending {
			return next, nil, nil
		}
		k := a.Key
		k.Phase = Ready
		w := clone(next.Outstanding[k.Transaction])
		return next, []Effect{{Key: k, Execute: w.Execute, Deliver: w.Deliver}}, nil
	}
	if r.Complete {
		return fail(errors.New("run completed"))
	}
	if (r.ID == "") != (e.Start != nil) {
		return fail(errors.New("expected exactly one start"))
	}
	n := clone(r)
	e = clone(e)
	phase := Internal
	tx := r.Sequence + 1
	var work *Work
	switch {
	case e.Start != nil:
		s := e.Start
		if s.ID == "" {
			return fail(errors.New("missing run id"))
		}
		if err := capabilities.Check(p, s.Authority, s.Input); err != nil {
			return fail(err)
		}
		n = Run{ID: s.ID, Authority: s.Authority, Program: node.Digest(p), Frames: map[int]*process.Frame{}, Processes: map[int]*process.Process{}, Outstanding: map[int]Work{}, Conversations: map[int]Conversation{}}
		if _, err := n.enter(p, nil, p.Entry, s.Input, true); err != nil {
			return fail(err)
		}
	case e.Cancel:
		if len(n.Outstanding) != 0 {
			return fail(errors.New("reconcile outstanding work before cancellation"))
		}
		n.cancel()
	case e.Message != nil:
		m := *e.Message
		if m.Sender != 0 || !p.Endpoints[m.Endpoint].Host {
			return fail(errors.New("untrusted endpoint"))
		}
		if err := n.send(p, m); err != nil {
			return fail(err)
		}
	case e.Tick:
		if len(n.Runnable) == 0 {
			return fail(ErrBlocked)
		}
		if n.Steps >= p.Limits.Steps {
			return fail(errors.New("run step limit"))
		}
		n.Steps++
		var err error
		work, err = n.advance(p, m.Interpreter)
		if err != nil {
			return fail(err)
		}
		if work != nil {
			phase = Pending
			n.Outstanding[tx] = *work
		}
	case e.Response != nil:
		a := e.Response
		tx = a.Key.Transaction
		w, ok := n.Outstanding[tx]
		if !ok || a.Key.Run != r.ID || a.Key.Phase != Ready || a.Observation == nil || a.Failure != "" {
			return fail(ErrResponse)
		}
		o := a.Observation
		if !valid(o.Outcome.Value, p.Limits.Bytes) || !valid(o.Outcome.Error, p.Limits.Bytes) {
			o.Outcome = process.Outcome{Error: "observation exceeds byte limit"}
		}
		if w.Execute != nil && w.Execute.Operation == "cd" && o.Outcome.Error == "" {
			// A runtime response cannot supply a different working directory.
			rdir := w.Execute.Path
			n.Frames[w.Frame].Directory = rdir
			o.Outcome.Value = rdir
		}
		if w.Execute != nil && w.Execute.Operation == "model" {
			c := n.Conversations[w.Frame]
			c.Session = Session{}
			if o.Outcome.Error == "" {
				c.Session = o.Session
				c.Context = append(c.Context, Exchange{w.Execute.Value, o.Outcome.Value})
			}
			n.Conversations[w.Frame] = c
		}
		delete(n.Outstanding, tx)
		n.resume(n.Frames[w.Frame], o.Outcome)
		phase = Result
	}
	n.Sequence++
	k := Key{n.ID, tx, phase}
	record := Record{Format: Format, Key: k, Event: e, Intent: work, StateDigest: node.Digest(n)}
	if e.Start != nil {
		record.Snapshot = clone(&p)
	}
	r.Barrier = &Proposal{record, &n}
	return r, []Effect{{Key: k, Commit: clone(&record)}}, nil
}

// Validate the exact committed record by recomputing it, including the
// scheduled request. Ignore dispatch effects even for the final intent.
func Replay(p node.Program, records []Record) (Run, error) { return Machine{}.Replay(p, records) }
func (m Machine) Replay(p node.Program, records []Record) (Run, error) {
	var r Run
	for i, rec := range records {
		n, fx, err := m.Step(p, r, rec.Event)
		if err != nil || len(fx) != 1 || node.Digest(fx[0].Commit) != node.Digest(rec) {
			return Run{}, fmt.Errorf("journal mismatch at record %d: %v", i, err)
		}
		r, _, err = m.Step(p, n, Event{Response: &Response{Key: rec.Key}})
		if err != nil {
			return Run{}, err
		}
	}
	return r, nil
}

func valid(v string, limit int) bool { return utf8.ValidString(v) && len(v) <= limit }
