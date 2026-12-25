package main

import (
	"errors"
	"reflect"
)

var launchWorker = handle(object{"supervisor": "launch worker"})
var killWorker = handle(object{"supervisor": "kill worker"})

type workerBinding struct {
	launch, pid, kill, stopped int
}

func workerOperation(name string) bool { return name == launchWorker.Name || name == killWorker.Name }

func (v *evidence) workerInput(f *Handle) *Handle {
	w := v.worker
	if f.Name == launchWorker.Name {
		return handle(object{"boot": v.boot, "target": "self", "role": "worker"})
	}
	input := object{"boot": v.boot, "launch": num(w.launch), "pid": num(w.pid), "signal": "KILL"}
	if w.stopped == 0 {
		input["reason"] = "shutdown"
	} else {
		input["invocation"] = num(w.stopped)
	}
	return handle(input)
}

func (l *Log) workerCrossing(c Crossing) error {
	v := l.v2
	if !v.isolated {
		return errors.New("worker outside isolated boot")
	}
	w := &v.worker
	if c.Of == 0 {
		if c.After != 0 || c.Z != "" || c.X != v.workerInput(l.handles[c.F]).Name {
			return errors.New("unbound worker operation")
		}
		if c.F == launchWorker.Name {
			if w.launch != 0 {
				return errors.New("worker already launched")
			}
			w.launch = c.N
		} else {
			if w.pid <= 0 || w.kill != 0 || w.stopped != 0 && w.stopped != c.N-1 {
				return errors.New("unmatched worker kill")
			}
			w.kill = c.N
		}
		return nil
	}
	if l.result[c.Of] != 0 || c.Of != c.N-1 || c.Of != w.launch && c.Of != w.kill {
		return errors.New("unmatched worker outcome")
	}
	z := l.handles[c.Z]
	if why := z.str("failure"); why != "" && z.Name == handle(object{"failure": why}).Name {
		if c.Of == w.launch {
			*w = workerBinding{}
		}
		return nil
	}
	if c.Of == w.launch {
		pid, _ := whole(z.field("pid"))
		if pid <= 0 || z.Name != handle(object{"pid": num(pid)}).Name {
			return errors.New("invalid worker PID")
		}
		w.pid = pid
	} else if z.Name != handle(object{"accepted": true}).Name {
		return errors.New("invalid worker kill outcome")
	}
	return nil
}

func (v *evidence) workerExit(pid, code int) object {
	return object{"kind": "worker exit", "boot": v.boot, "launch": num(v.worker.launch), "pid": num(pid), "code": num(code)}
}

func (v *evidence) takeExit(r object) error {
	code, ok := whole(r["code"])
	if !ok || code < -1 || code > 255 || v.worker.pid <= 0 || !reflect.DeepEqual(r, v.workerExit(v.worker.pid, code)) {
		return errors.New("invalid worker exit")
	}
	v.worker = workerBinding{}
	return nil
}

// Each hook runs on the serial engine thread. Sync the failed invocation
// first, even when the worker was already gone before a signal was needed.
func (e *Engine) attachWorker() {
	s := e.s
	w := &s.meter.worker
	finishStop := func() error {
		if e.failed != nil {
			return e.failed
		}
		if s.stop != nil && w.Reason != "" {
			s.stop(w.Reason)
		}
		return e.commit()
	}
	var pending int
	w.Before = func(operation string, pid int) error {
		f := launchWorker
		if operation == "kill" {
			if err := finishStop(); err != nil {
				return err
			}
			f = killWorker
		}
		x := e.v.workerInput(f)
		s.add(f, x)
		pending = s.record(Crossing{F: f.Name, X: x.Name})
		return e.commit()
	}
	w.After = func(operation string, pid int, failure string) error {
		o := object{"accepted": true}
		if failure != "" {
			o = object{"failure": clean(failure)}
		} else if operation == "launch" {
			o = object{"pid": num(pid)}
		}
		z := handle(o)
		s.add(z)
		s.record(Crossing{Of: pending, Z: z.Name})
		return e.commit()
	}
	w.Exited = func(pid, code int) error {
		if err := finishStop(); err != nil {
			return err
		}
		if err := e.fact(e.v.workerExit(pid, code)); err != nil {
			return err
		}
		return e.commit()
	}
}
