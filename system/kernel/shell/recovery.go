package shell

import (
	"context"
	"errors"
	"maps"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/process"
	"skyra/system/kernel/run"
	"slices"
)

// Witness is supplied by the trusted runtime. Current inspects the same
// descriptor-relative path as Exec. Success reconstructs its normal receipt.
type Inspector interface {
	Current(context.Context, run.Execute) (string, error)
}
type Witness interface {
	Inspector
	Prepare(context.Context, run.Execute) (run.Expectation, error)
	Success(run.Execute) run.Observation
}

type Card struct {
	Transaction, Frame                      int
	Operation, Path, Before, After, Current string
}

func (s *Shell) Decide(tx int, decision run.Decision) error {
	if decision == "" {
		return errors.New("missing recovery choice")
	}
	return s.resolve(tx, run.Human, decision, run.Observation{})
}
func (s *Shell) resolve(tx int, source run.Resolution, choice run.Decision, o run.Observation) error {
	_, err := s.apply(run.Event{Response: &run.Response{Source: source, Decision: choice, Key: run.Key{Run: s.State.ID, Transaction: tx, Phase: run.Ready}, Observation: &o}})
	if err == nil {
		delete(s.Cards, tx)
	}
	return err
}

// Restore validates a journal without contacting external services. Only
// the active host may subsequently drive recovery, never a handoff candidate.
func (s *Shell) recoverWork(ctx context.Context) ([]run.Effect, error) {
	var repeats []run.Effect
	s.Cards = map[int]Card{}
	for _, tx := range slices.Sorted(maps.Keys(s.State.Outstanding)) {
		w := s.State.Outstanding[tx]
		card := Card{Transaction: tx, Frame: w.Frame, Operation: "deliver"}
		key := run.Key{Run: s.State.ID, Transaction: tx, Phase: run.Ready}
		if x := w.Execute; x != nil {
			card.Operation, card.Path = x.Operation, x.Path
			d := x.Definition()
			if x.Pipeline != nil {
				card.Operation = x.Pipeline.Next.Name
				card.Path = x.Pipeline.Next.Path
			}
			if x.Probe || d.Recovery == capabilities.Repeat {
				c := *x
				if d.Kind == "model" {
					c.Conversation.Session = run.Session{}
					if s.Notice != nil {
						s.Notice("Repeating an interrupted model request in a fresh session. Additional usage may apply.")
					}
				}
				repeats = append(repeats, run.Effect{Key: key, Execute: &c})
				continue
			}
			if rt, ok := s.Runtime.(Inspector); ok && x.Expected != nil && d.Recovery == capabilities.Witness {
				card.Before, card.After = x.Expected.Before, x.Expected.After
				current, err := rt.Current(ctx, *x)
				if err == nil {
					card.Current = current
					switch current {
					case card.After:
						var success run.Observation
						if x.Pipeline != nil {
							step := x.Pipeline.Next
							success.Receipt = &process.Receipt{Stage: step, Outcome: process.Outcome{Value: step.Success}}
							success.Next = &process.Stage{Name: "plan"}
						} else {
							adapter, ok := rt.(Witness)
							if !ok {
								return nil, errors.New("missing witness receipt adapter")
							}
							success = adapter.Success(*x)
						}
						if err := s.resolve(tx, run.Witnessed, "", success); err != nil {
							return nil, err
						}
						continue
					case card.Before:
						if err := s.resolve(tx, run.Witnessed, run.Retry, run.Observation{}); err != nil {
							return nil, err
						}
						continue
					}
				}
			}
		} else if dedup, ok := s.Host.(interface{ Deduplicates() bool }); ok && dedup.Deduplicates() {
			repeats = append(repeats, run.Effect{Key: key, Deliver: w.Deliver})
			continue
		}
		if !w.Parked && w.Execute != nil && w.Execute.Definition().Kind != "" {
			if _, err := s.apply(run.Event{Park: tx}); err != nil {
				return nil, err
			}
		}
		s.Cards[tx] = card
	}
	return repeats, nil
}
