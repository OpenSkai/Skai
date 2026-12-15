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
)

type Runtime interface {
	Exec(context.Context, run.Execute) (run.Observation, error)
}
type Endpoint interface {
	Deliver(context.Context, run.Deliver) error
}
type Shell struct {
	Machine run.Machine
	Program node.Program
	Journal journal.Journal
	Runtime Runtime
	Host    Endpoint
	State   run.Run
	stopped error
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
	return dispatch, nil
}

// Reconcile accepts a trusted observation for an uncertain operation. A
// provider whose session may have advanced must start a new session.
func (s *Shell) Reconcile(tx int, o run.Observation) error {
	o.Session = run.Session{}
	_, err := s.apply(run.Event{Response: &run.Response{Key: run.Key{Run: s.State.ID, Transaction: tx, Phase: run.Ready}, Observation: &o}})
	return err
}

func (s *Shell) Drive(ctx context.Context, event *run.Event) error {
	if s.stopped != nil {
		return s.stopped
	}
	if len(s.State.Outstanding) > 0 {
		return ErrUnresolved
	}
	if event != nil {
		if !event.Cancel && event.Start == nil && event.Message == nil {
			return errors.New("expected start, cancellation or host message")
		}
		if event.Start != nil {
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
	for !s.State.Complete && len(s.State.Runnable) > 0 {
		if err := ctx.Err(); err != nil {
			return err
		}
		fx, err := s.apply(run.Event{Tick: true})
		if err != nil {
			return err
		}
		for _, f := range fx {
			var o run.Observation
			switch {
			case f.Execute != nil && s.Runtime != nil:
				o, err = s.Runtime.Exec(ctx, *f.Execute)
			case f.Deliver != nil && s.Host != nil:
				err = s.Host.Deliver(ctx, *f.Deliver)
			default:
				err = errors.New("no handler")
			}
			if err != nil {
				o = run.Observation{}
				o.Outcome.Error = err.Error()
			}
			if _, err = s.apply(run.Event{Response: &run.Response{Key: f.Key, Observation: &o}}); err != nil {
				return err
			}
		}
	}
	return nil
}
