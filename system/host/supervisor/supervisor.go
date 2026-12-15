// Package supervisor coordinates single-owner worker handoff at a durable
// boundary. Factories must reopen and replay the same pinned run.
package supervisor

import (
	"errors"
	"skyra/system/host/boot"
	"skyra/system/kernel/node"
)

type Factory func() (*boot.Worker, error)
type Supervisor struct {
	Current *boot.Worker
	Open    Factory
}

func (s *Supervisor) Replace(next Factory) error {
	if s.Current == nil || s.Open == nil {
		return errors.New("no current worker")
	}
	state := node.Digest(s.Current.State)
	if err := s.Current.Close(); err != nil {
		return err
	}
	s.Current = nil
	start := func(open Factory) error {
		w, err := open()
		if err != nil {
			return err
		}
		if node.Digest(w.State) != state {
			w.Close()
			return errors.New("incompatible worker state")
		}
		s.Current = w
		s.Open = open
		return nil
	}
	if err := start(next); err != nil {
		return errors.Join(err, start(s.Open))
	}
	return nil
}
