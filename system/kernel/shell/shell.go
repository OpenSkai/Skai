// Package shell is a single-owner event loop. A failed commit stops this
// instance. Reopen and replay to determine what was durable.
package shell

import (
	"context"
	"errors"
	"fmt"
	"skyra/system/kernel/journal"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"sync"
)

type Runtime interface {
	Exec(context.Context, run.Execute) (run.Observation, error)
}
type Endpoint interface {
	Deliver(context.Context, run.Deliver) error
}
type Shell struct {
	Cards   map[int]Card
	Notice  func(string)
	Machine run.Machine
	Program node.Program
	Journal journal.Journal
	Runtime Runtime
	Host    Endpoint
	// Committed, if set, sees each state after its transition is durable.
	Committed func(run.Run)
	State     run.Run
	stopped   error
}

var ErrUnresolved = errors.New("outstanding intent requires reconciliation")

func (s *Shell) Recover() error {
	records, err := s.Journal.Records()
	if err != nil {
		return err
	}
	if len(records) > 0 && s.Program.Revision == "" {
		if records[0].Snapshot == nil {
			return errors.New("missing program snapshot")
		}
		s.Program = *records[0].Snapshot
	}
	state, err := s.Machine.Replay(s.Program, records)
	if err != nil {
		return err
	}
	s.State = state
	return nil
}

func (s *Shell) apply(event run.Event) ([]run.Effect, error) {
	if s.stopped != nil {
		return nil, s.stopped
	}
	proposed, fx, err := s.Machine.Step(s.Program, s.State, event)
	if err != nil {
		return nil, err
	}
	if len(fx) != 1 || fx[0].Commit == nil {
		return nil, errors.New("expected commit")
	}
	ack := run.Response{Key: fx[0].Key}
	if err = s.Journal.Commit(*fx[0].Commit); err != nil {
		ack.Failure = err.Error()
		s.stopped = fmt.Errorf("commit failed: %w", err)
		_, _, _ = s.Machine.Step(s.Program, proposed, run.Event{Response: &ack})
		return nil, s.stopped
	}
	next, dispatch, err := s.Machine.Step(s.Program, proposed, run.Event{Response: &ack})
	if err != nil {
		s.stopped = err
		return nil, err
	}
	s.State = next
	if s.Committed != nil {
		s.Committed(next)
	}
	return dispatch, nil
}

// Reconcile accepts a trusted observation for an uncertain operation. A
// provider whose session may have advanced must start a new session.
func (s *Shell) Reconcile(tx int, o run.Observation) error {
	o.Session = run.Session{}
	return s.resolve(tx, run.Human, "", o)
}

func (s *Shell) Drive(ctx context.Context, event *run.Event) error {
	if s.stopped != nil {
		return s.stopped
	}

	if event != nil {
		if !event.Cancel && event.Start == nil && event.Message == nil {
			return errors.New("expected start, cancellation or host message")
		}
		if event.Start != nil {
			copy := *event
			start := *event.Start
			_, start.Probes = s.Runtime.(Witness)
			copy.Start = &start
			event = &copy
			records, err := s.Journal.Records()
			if err != nil {
				return err
			}
			if len(records) != 0 {
				return errors.New("journal already contains a run")
			}
		}
		if _, err := s.apply(*event); err != nil {
			return err
		}
	}
	repeats, err := s.recoverWork(ctx)
	if err != nil {
		return err
	}
	return s.pump(ctx, repeats)
}

// Workers return observations only. The owner commits every transition in
// completion order and never dispatches an intent before its durable ack.
func (s *Shell) pump(ctx context.Context, initial []run.Effect) error {
	ctx, cancel := context.WithCancel(ctx)
	var workers sync.WaitGroup
	var deliveries sync.Mutex
	defer func() { cancel(); workers.Wait() }()
	results := make(chan run.Response)
	active := 0
	launch := func(f run.Effect, source run.Resolution) {
		active++
		workers.Add(1)
		go func() {
			defer workers.Done()
			// The host can own a single stream (for example a JSON encoder).
			if f.Deliver != nil {
				deliveries.Lock()
				defer deliveries.Unlock()
			}
			if ctx.Err() != nil {
				return
			}
			o, err := s.dispatch(ctx, f)
			if err != nil {
				o.Outcome.Error = err.Error()
			}
			if ctx.Err() != nil {
				return
			}
			select {
			case results <- run.Response{Source: source, Key: f.Key, Observation: &o}:
			case <-ctx.Done():
			}
		}()
	}
	for _, f := range initial {
		launch(f, run.Repeated)
	}
	for active > 0 || len(s.State.Runnable) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		var event run.Event
		if len(s.State.Runnable) == 0 {
			select {
			case response := <-results:
				event.Response = &response
			case <-ctx.Done():
				return ctx.Err()
			}
		} else {
			select {
			case response := <-results:
				event.Response = &response
			default:
				event.Tick = true
			}
		}
		if event.Response != nil {
			active--
		}
		effects, err := s.apply(event)
		if err != nil {
			return err
		}
		for _, f := range effects {
			launch(f, "")
		}
	}
	if len(s.State.Outstanding) > 0 {
		return ErrUnresolved
	}
	return nil
}

func (s *Shell) dispatch(ctx context.Context, f run.Effect) (run.Observation, error) {
	switch {
	case f.Execute != nil && s.Runtime != nil:
		if f.Execute.Probe {
			rt, ok := s.Runtime.(Witness)
			if !ok {
				return run.Observation{}, errors.New("missing witness adapter")
			}
			proof, err := rt.Prepare(ctx, *f.Execute)
			return run.Observation{Proof: &proof}, err
		}
		if x := f.Execute; x.Expected != nil {
			rt, ok := s.Runtime.(Inspector)
			if !ok {
				return run.Observation{}, errors.New("missing witness adapter")
			}
			actual, err := rt.Current(ctx, *x)
			if err != nil {
				return run.Observation{}, err
			}
			if actual != x.Expected.Before {
				return run.Observation{}, errors.New("file changed since intent")
			}
		}
		return s.Runtime.Exec(ctx, *f.Execute)
	case f.Deliver != nil && s.Host != nil:
		return run.Observation{}, s.Host.Deliver(ctx, *f.Deliver)
	default:
		return run.Observation{}, errors.New("no handler")
	}
}
