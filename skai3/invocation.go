package main

import (
	"errors"
	"time"
)

const actionLimit = 2 * time.Second

// Keep the meter for suspended actions. Only worker turns consume execution
// time. Waiting for a command or another action does not run down this clock.
type meter struct {
	worker  Worker
	actions map[int]WorkerStats
	last    WorkerStats
}

func (m *meter) call(act int, f *Handle, x Opened) ([]*Handle, string, error) {
	if m.actions == nil {
		m.actions = map[int]WorkerStats{}
	}
	sum := m.actions[act]
	made, t, err := m.worker.Call(f, x, actionLimit-sum.Execution)
	sum.Execution += t.Execution
	sum.Queue += t.Queue
	sum.Termination += t.Termination
	sum.Replacement += t.Replacement
	sum.PeakRSS = max(sum.PeakRSS, t.PeakRSS)
	sum.Stop = t.Stop
	m.actions[act] = sum
	return made, t.Stop, err
}
func (m *meter) finish(act int) {
	m.last = m.actions[act]
	delete(m.actions, act)
}

// V1 identifies the invocation, source and input by the crossing itself.
// V2 redundantly binds the observation to those fields for structural replay.
func (l *Log) workerFailure(c Crossing, reason string) *Handle {
	if l.v2 == nil {
		if reason == errWorkerDepth.Error() {
			return handle(object{"failed": reason, "returned": "<depth limit>"})
		}
		return failed(reason)
	}
	return handle(object{"failed": reason, "invocation": num(c.N), "core": c.F, "input": c.X})
}

func (l *Log) stopped(c Crossing) (bool, error) {
	if c.F == "" || c.Z == "" || kind(l.handles[c.F]) != "core" {
		return false, nil
	}
	z := l.handles[c.Z]
	reason := z.str("failed")
	if !workerStops[reason] {
		if l.v2 != nil && z.field("invocation") != nil {
			return false, errors.New("unknown worker stop")
		}
		return false, nil
	}
	if l.workerFailure(c, reason).Name != c.Z {
		return false, errors.New("invalid worker stop")
	}
	return true, nil
}

func (s *Supervisor) invoke(f, x *Handle, after int) (int, error) {
	s.add(f, x)
	c := Crossing{N: len(s.log.crossings) + 1, F: f.Name, X: x.Name, After: after}
	// A termination intent can require a sync before Call returns. In this
	// case close the action with its observed failure before the new crossing.
	recordStop := func(reason string) int {
		if c.Z == "" {
			z := s.log.workerFailure(c, reason)
			s.add(z)
			c.Z = z.Name
			s.record(c)
		}
		return c.N
	}
	s.stop = recordStop
	defer func() { s.stop = nil }()
	made, reason, err := s.meter.call(s.log.act(after), f, s.log.opened(x))
	if err != nil {
		return 0, err
	}
	if reason != "" {
		return recordStop(reason), nil
	}
	s.add(made...)
	c.Z = made[len(made)-1].Name
	return s.record(c), nil
}
