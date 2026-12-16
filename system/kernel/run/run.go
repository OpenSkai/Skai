// Package run implements deterministic transitions. Only an acknowledged
// proposal becomes visible. Other branches can advance during external work.
package run

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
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

// Conversation keeps a session and its exchanges. State holds the length
// and running hash; the exchanges are a log the core reads only to start a
// fresh provider session.
type Conversation struct {
	Session Session
	Context *process.Log[Exchange] `json:"-"`
	Length  int
	Hash    string
}
type Execute struct {
	Pipeline                                  *process.Pipeline `json:",omitempty"`
	Probe                                     bool              `json:",omitempty"`
	Expected                                  *Expectation      `json:",omitempty"`
	Operation, Directory, Path, Value, System string
	FD                                        int
	Conversation                              Conversation
}
type Deliver struct {
	Transaction int    `json:",omitempty"`
	RunID       string `json:",omitempty"`
	Status      process.Status
	Reply       string
}
type Work struct {
	Parked           bool     `json:",omitempty"`
	ConcurrentWrites []string `json:",omitempty"`
	Frame            int
	Execute          *Execute
	Deliver          *Deliver
}
type Observation struct {
	FullFile bool             `json:",omitempty"`
	Parallel []process.Stage  `json:",omitempty"`
	Failed   bool             `json:",omitempty"`
	Next     *process.Stage   `json:",omitempty"`
	Receipt  *process.Receipt `json:",omitempty"`
	Proof    *Expectation     `json:",omitempty"`
	Outcome  process.Outcome
	Session  Session
}
type Response struct {
	Source      Resolution `json:",omitempty"`
	Decision    Decision   `json:",omitempty"`
	Key         Key
	Observation *Observation
	Failure     string
}
type Start struct {
	Probes    bool `json:",omitempty"`
	ID, Input string
	Authority capabilities.Authority
}
type Message struct {
	Endpoint, Value string
	Sender          int
}
type Event struct {
	Park     int `json:",omitempty"`
	Start    *Start
	Message  *Message
	Response *Response
	Tick     bool
	Cancel   bool
}

// Format 5 pins the executable catalog and carries stage and witness records.
// Format 4 chains StateDigest: each is H(previous digest, event, state
// change), and run state holds history lengths and running hashes rather
// than the exchanges. Format 3 recorded file operations as a descriptor, a
// relative path and the resolved workspace path. Replay rejects earlier
// records as mismatches.
const Format = 5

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
	Known           []FileSnapshot `json:"-"`
	Probes          bool
	Prepared        map[int]Expectation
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
	// Digest is the head of the state hash chain.
	Digest string

	// Frames and processes this step copied. A step writes only to these.
	frames, processes map[int]bool
}

// next starts a step: it copies the run's tables, not the frames or
// processes they point to. Those are copied on first write.
func (r Run) next() Run {
	n := r
	n.Prepared = maps.Clone(r.Prepared)
	n.Processes = maps.Clone(r.Processes)
	n.Frames = maps.Clone(r.Frames)
	n.Runnable = slices.Clone(r.Runnable)
	n.Receivers = slices.Clone(r.Receivers)
	n.Messages = slices.Clone(r.Messages)
	n.Outstanding = maps.Clone(r.Outstanding)
	n.Conversations = maps.Clone(r.Conversations)
	n.frames, n.processes = map[int]bool{}, map[int]bool{}
	return n
}

// frame returns a frame this step may write.
func (r *Run) frame(id int) *process.Frame {
	f := r.Frames[id]
	if r.frames[id] {
		return f
	}
	c := *f
	c.Grants = slices.Clone(f.Grants)
	c.Descriptors = maps.Clone(f.Descriptors)
	c.Children = slices.Clone(f.Children)

	c.Notices = slices.Clone(f.Notices)
	c.Results = maps.Clone(f.Results)
	r.Frames[id] = &c
	r.frames[id] = true
	return &c
}

// process returns a process this step may write.
func (r *Run) process(pid int) *process.Process {
	p := r.Processes[pid]
	if r.processes[pid] {
		return p
	}
	c := *p
	c.Resources = maps.Clone(p.Resources)
	r.Processes[pid] = &c
	r.processes[pid] = true
	return &c
}

// change is what a step hashes into the chain: the run's bounded tables and
// the frames and processes the step wrote. Its size does not grow with
// history.
func (r *Run) change() any {
	frames := map[int]*process.Frame{}
	for id := range r.frames {
		frames[id] = r.Frames[id]
	}
	procs := map[int]*process.Process{}
	for id := range r.processes {
		procs[id] = r.Processes[id]
	}
	return struct {
		Probes          bool
		Prepared        map[int]Expectation
		ID, Program     string
		Authority       capabilities.Authority
		Sequence, Steps int
		Runnable        []int
		Receivers       []int
		Messages        []Message
		Outstanding     map[int]Work
		Conversations   map[int]Conversation
		Complete        bool
		Result          process.Outcome
		Frames          map[int]*process.Frame
		Processes       map[int]*process.Process
	}{r.Probes, r.Prepared, r.ID, r.Program, r.Authority, r.Sequence, r.Steps, r.Runnable, r.Receivers, r.Messages, r.Outstanding, r.Conversations, r.Complete, r.Result, frames, procs}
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

// Interpreter is a deterministic image ABI. Start prepares an evaluator
// that answers the frame's recorded history and then blocks at each new
// effect. Implementations may inspect only pinned inputs and the transcript.
type Interpreter interface {
	Start(source, directory string, frame process.Frame, steps int) (process.Evaluator, error)
}

// Machine is the core with an optional cache of live evaluators. The cache
// is not run state: with or without it, every step's result is the same.
type Machine struct {
	Interpreter Interpreter
	Cache       *Cache
}

func Step(p node.Program, r Run, e Event) (Run, []Effect, error) {
	return Machine{}.Step(p, r, e)
}
func (m Machine) Step(p node.Program, r Run, e Event) (Run, []Effect, error) {
	fail := func(err error) (Run, []Effect, error) { return r, nil, err }
	if r.ID != "" && r.Program != node.Digest(p) {
		return fail(errors.New("program changed"))
	}
	kinds := 0
	for _, ok := range []bool{e.Park != 0, e.Cancel, e.Tick, e.Start != nil, e.Response != nil, e.Message != nil} {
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
		next := *b.Next
		if a.Key.Phase != Pending {
			return next, nil, nil
		}
		k := a.Key
		k.Phase = Ready
		w := next.Outstanding[k.Transaction]
		var x *Execute
		if w.Execute != nil {
			c := *w.Execute
			if c.Pipeline != nil {
				flow := *c.Pipeline
				flow.Done = slices.Clone(flow.Done)
				c.Pipeline = &flow
			}
			if c.Expected != nil {
				ex := *c.Expected
				c.Expected = &ex
			}
			x = &c
		}
		var d *Deliver
		if w.Deliver != nil {
			c := *w.Deliver
			d = &c
		}
		return next, []Effect{{Key: k, Execute: x, Deliver: d}}, nil
	}
	if r.Complete {
		return fail(errors.New("run completed"))
	}
	if (r.ID == "") != (e.Start != nil) {
		return fail(errors.New("expected exactly one start"))
	}
	n := r.next()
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
		n = Run{Probes: s.Probes, ID: s.ID, Authority: s.Authority, Program: node.Digest(p), Frames: map[int]*process.Frame{}, Processes: map[int]*process.Process{}, Outstanding: map[int]Work{}, Conversations: map[int]Conversation{}, frames: map[int]bool{}, processes: map[int]bool{}}
		if _, err := n.enter(p, nil, p.Entry, s.Input, true); err != nil {
			return fail(err)
		}
	case e.Park != 0:
		w, ok := n.Outstanding[e.Park]
		if !ok || w.Parked || w.Execute == nil {
			return fail(ErrResponse)
		}
		w.Parked = true
		n.Outstanding[e.Park] = w
		n.wakeQueued(w.Execute.Definition().Kind)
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
		work, err = n.advance(p, m)
		if err != nil {
			return fail(err)
		}
		if work != nil {
			phase = Pending
			n.prepare(work)
			if work.Deliver != nil {
				work.Deliver.RunID = n.ID
				work.Deliver.Transaction = tx
			}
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
		if o.Receipt != nil && (!valid(o.Receipt.Outcome.Value, p.Limits.Bytes) || !valid(o.Receipt.Outcome.Error, p.Limits.Bytes)) {
			*o = Observation{Outcome: process.Outcome{Error: "stage receipt exceeds byte limit"}}
		}
		if !valid(o.Outcome.Value, p.Limits.Bytes) || !valid(o.Outcome.Error, p.Limits.Bytes) {
			o.Outcome = process.Outcome{Error: "observation exceeds byte limit"}
		}
		delete(n.Outstanding, tx)
		if err := n.resolve(p, w, tx, a); err != nil {
			return fail(err)
		}
		phase = Result
	}
	n.Sequence++
	k := Key{n.ID, tx, phase}
	n.Digest = process.Chain(r.Digest, struct {
		Event  Event
		Change any
	}{e, n.change()})
	m.Cache.sweep(n)
	record := Record{Format: Format, Key: k, Event: e, Intent: work, StateDigest: n.Digest}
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
