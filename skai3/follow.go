package main

import (
	"errors"
	"fmt"
)

const maxAsks = 100

// step tells a core of a crossing.
func step(memory string, c Crossing, z string) *Handle {
	return handle("step", memory, c.F, c.X, z)
}

// next says what follows from crossing n: which function, and what it is given.
// Neither, if the action has ended. This is all there is to an action.
func (l *Log) next(n int) (f, x *Handle, err error) {
	c := l.at(n)
	z := l.output(n)
	act := l.act(n)
	state, ok := l.sceneOf(act)
	if z == nil || !ok {
		return nil, nil, errors.New("it goes back to nothing that came out of an act on a state")
	}
	switch kind(l.handles[c.F]) {
	case "actor":
		core := l.config.cores[state.core]
		if core == "" {
			return nil, nil, fmt.Errorf("there is no core %s", state.core)
		}
		return l.handles[core], step(nothing.Name, c, z.Name), nil

	case "core":
		out, err := readOutput(z)
		switch {
		case err != nil:
			return nil, nil, err
		case out.request != "": // a name may be empty, and nobody answers to it
			f, x = l.answerer(n, out, state.now())
			return f, x, nil
		case len(out.put) > 0:
			if len(state.now().others(out, act, l.by(act))) == 0 {
				return put, l.putInput(n, state.now()), nil
			}
			value := object{"actor": l.by(act), "act": num(act), "edit": state.core}
			return authority, handle(value, l.config.Name, state.now().name(), z.Name), nil
		}
		return nil, nil, nil // refused, or failed

	case "authority":
		x := l.handles[c.X]
		switch {
		case z.field("failed") != nil:
			return nil, nil, nil
		case x.field("edit") != nil:
			return put, l.putInput(c.After, state.now()), nil
		case z.field("granted") != nil && (len(z.Parts) != 1 || len(x.Parts) != 2):
			return nil, nil, errors.New("it was granted nothing")
		case z.field("granted") != nil:
			return l.handles[z.Parts[0]], l.handles[x.Parts[1]], nil
		}
		return l.tells(n, z)

	case "read", "seen", "change", "command":
		return l.tells(n, z)
	}
	return nil, nil, nil // a put
}

// tells has the core that asked told of crossing n, which answers it.
func (l *Log) tells(n int, z *Handle) (f, x *Handle, err error) {
	for _, asked := range l.before(n)[1:] {
		if kind(l.handles[asked.F]) != "core" {
			continue // it was granted a command, and is not told of that
		}
		out, err := readOutput(l.output(asked.N))
		if err != nil {
			return nil, nil, err
		}
		return l.handles[asked.F], step(out.memory, l.at(n), z.Name), nil
	}
	return nil, nil, errors.New("no core asked for this")
}

// putInput is what put is given after the last step n.
func (l *Log) putInput(n int, present State) *Handle {
	act := l.act(n)
	parts := append([]string{present.name(), l.outputName(n)}, l.answers(n, read)...)
	return handle(object{"act": num(act), "by": l.by(act)}, parts...)
}

// answerer says who answers what the core asked in crossing n.
func (l *Log) answerer(n int, out Output, present State) (f, x *Handle) {
	request, ask := l.handles[out.request], l.asks(n)
	if ask <= maxAsks {
		if _, ok := readRequest(request); ok && out.ask == "read" {
			return read, now(present, out.request)
		}
		if _, ok := seenRequest(request); ok && out.ask == "seen" {
			return seen, handle("then", l.at(l.act(n)).X, out.request)
		}
		if _, ok := changeRequest(request); ok && out.ask == "change" {
			return change, now(present, out.request)
		}
	}
	value := object{"actor": l.by(l.act(n)), "asked": out.ask, "ask": num(ask)}
	return authority, handle(value, l.config.Name, out.request)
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
	for n != 0 && l.at(n).After != 0 {
		n = l.at(n).After
	}
	return n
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
	if c.F != put.Name {
		return object{"act": num(act), "done": z.field("done"), "state": nil}
	}
	out := l.handles[l.handles[c.X].Parts[1]]
	return object{"act": num(act), "done": out.field("done"), "state": z.Name}
}
