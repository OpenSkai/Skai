package main

import (
	"errors"
	"fmt"
)

const maxAsks = 100

// Choices are what an action needs that its log cannot tell in advance. When a log
// is verified, the crossing that was recorded is what was chosen.
type Choices interface {
	core(name string) *Handle           // the source this name stands for now, or nil
	command(actor, name string) *Handle // what this actor was granted, or nil
}

// step tells a core of a crossing.
func step(memory string, c Crossing, z string) *Handle {
	return handle("step", memory, c.F, c.X, z)
}

// next says what follows from crossing n: which function, and what it is given.
// Neither, if the action has ended. This is all there is to an action.
func (l *Log) next(n int, choose Choices) (f, x *Handle, err error) {
	c := l.at(n)
	z := l.output(n)
	act := l.act(n)
	state, ok := l.states[l.at(act).X]
	if z == nil || !ok || kind(l.handles[l.at(act).F]) != "actor" {
		return nil, nil, errors.New("it goes back to nothing that came out of an act on a state")
	}
	switch kind(l.handles[c.F]) {
	case "actor":
		f = choose.core(state.core)
		if f == nil {
			return nil, nil, fmt.Errorf("there is no core %s", state.core)
		}
		return f, step(nothing.Name, c, z.Name), nil

	case "core":
		out, err := readOutput(z)
		switch {
		case err != nil:
			return nil, nil, err
		case out.request != "": // a name may be empty, and nobody answers to it
			f, x = l.answerer(n, out, state.now(), choose)
			return f, x, nil
		case len(out.put) > 0:
			value := object{"act": num(act), "by": l.by(act)}
			return put, handle(value, append([]string{state.now().name(), z.Name}, l.answers(n, read)...)...), nil
		}
		return nil, nil, nil // refused, or failed

	case "read", "change", "command", "authority":
		if kind(l.handles[c.F]) == "authority" && z.field("failed") != nil {
			return nil, nil, nil
		}
		asked := l.at(c.After)
		out, err := readOutput(l.output(asked.N))
		if err != nil {
			return nil, nil, err
		}
		return l.handles[asked.F], step(out.memory, c, z.Name), nil
	}
	return nil, nil, nil // a put, or a look
}

// answerer says who answers what the core asked in crossing n.
func (l *Log) answerer(n int, out Output, present State, choose Choices) (f, x *Handle) {
	by := l.by(l.act(n))
	request := l.handles[out.request]
	if l.asks(n) <= maxAsks {
		_, reads := readRequest(request)
		_, changes := changeRequest(request)
		if out.ask == "read" && reads {
			return read, now(present, out.request)
		}
		if out.ask == "change" && changes {
			return change, now(present, out.request)
		}
		if command := choose.command(by, out.ask); command != nil {
			return command, request
		}
	}
	return authority, handle(object{"actor": by, "asked": out.ask}, out.request)
}

// refusal is what authority says to what it was given after crossing n. It is not a
// function of its input alone, which is why it is not run again.
func (l *Log) refusal(n int, x *Handle) *Handle {
	name := x.str("asked")
	switch {
	case l.asks(n) > maxAsks:
		return failed(fmt.Sprintf("it asked more than %d times", maxAsks))
	case name == "read" || name == "change":
		return handle(object{"denied": "this makes no sense to " + name})
	}
	return handle(object{"denied": fmt.Sprintf("%s was not granted %s", x.str("actor"), name)})
}

// before lists the crossings of an action up to n, last first.
func (l *Log) before(n int) []Crossing {
	var out []Crossing
	for ; n != 0; n = l.at(n).After {
		out = append(out, l.at(n))
	}
	return out
}

// act is the act that crossing n goes back to.
func (l *Log) act(n int) int {
	chain := l.before(n)
	return chain[len(chain)-1].N
}

func (l *Log) by(act int) string { return l.handles[l.at(act).F].str("actor") }

// answers lists what f answered in this action up to n, in order.
func (l *Log) answers(n int, f *Handle) []string {
	var out []string
	for _, c := range l.before(n) {
		if c.F == f.Name {
			out = append([]string{l.outputName(c.N)}, out...)
		}
	}
	return out
}

// asks counts how often the core asked in this action up to n.
func (l *Log) asks(n int) int {
	asks := 0
	for _, c := range l.before(n) {
		if kind(l.handles[c.F]) == "core" {
			asks++ // each step but a last one asks, and this is only asked of one that does
		}
	}
	return asks
}

// answer is what an act is told, worked out from what followed from it.
func (l *Log) answer(act int) object {
	n := act
	for l.follower[n] != 0 {
		n = l.follower[n]
	}
	c, z := l.at(n), l.output(n)
	if z == nil {
		return object{"act": num(act), "unresolved": num(n)}
	}
	if why := z.field("failed"); why != nil {
		return object{"act": num(act), "failed": why}
	}
	frame := l.at(act).X
	if c.F != put.Name {
		return object{"act": num(act), "done": z.field("done"), "state": nil, "frame": frame}
	}
	if l.shown[l.by(act)][z.Name] == n {
		frame = z.Name
	}
	out := l.handles[l.handles[c.X].Parts[1]]
	return object{"act": num(act), "done": out.field("done"), "state": z.Name, "frame": frame}
}
