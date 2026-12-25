package main

import (
	"errors"
	"fmt"
	"strings"
)

// Everything here is a function of a handle and of what the log says about the
// handles in it, so verify can run it again.

var errInput = errors.New("this is not what the operation is given")

// run gives x to f, which must be able to repeat itself. The last handle is what came
// out. Those before it are new parts of it.
func (l *Log) run(f, x *Handle) ([]*Handle, error) {
	var z *Handle
	var err error
	switch kind(f) {
	case "look":
		z, err = l.look(x)
	case "seen", "read":
		z, err = l.read(x, kind(f))
	case "change":
		z, err = l.change(x)
	case "put":
		z, err = l.put(x)
	default:
		err = errors.New("it cannot be run again")
	}
	return []*Handle{z}, err
}

func (l *Log) look(x *Handle) (*Handle, error) {
	if len(x.Parts) != 1 || x.str("to") == "" {
		return nil, errInput
	}
	return l.handles[x.Parts[0]], nil
}

// now is what read and change are given: the present state, and what is asked of it.
func now(state State, request string) *Handle { return handle("now", state.name(), request) }

func (l *Log) asked(x *Handle) (state State, request *Handle, ok bool) {
	if len(x.Parts) != 2 {
		return
	}
	state, ok = l.states[x.Parts[0]]
	return state, l.handles[x.Parts[1]], ok
}

func placeRequest(h *Handle, operation string) ([]string, bool) {
	o, _ := h.Value.(object)
	places, ok := names(o[operation])
	return places, ok && len(o) == 1
}

func changeRequest(h *Handle) (int, bool) {
	o, _ := h.Value.(object)
	n, ok := whole(o["change"])
	return n, ok && len(o) == 1
}

// read says what places hold.
func (l *Log) read(x *Handle, operation string) (*Handle, error) {
	state, request, ok := l.asked(x)
	if !ok {
		return nil, errInput
	}
	places, ok := placeRequest(request, operation)
	if !ok {
		return nil, errInput
	}
	held := map[string]Held{}
	for _, place := range places {
		held[place] = state.holds(place)
	}
	value, parts := object{}, contents{}
	for _, place := range keys(held) {
		value[place] = parts.written(held[place])
	}
	return handle(value, parts.names...), nil
}

// change finds the state that an act made.
func (l *Log) change(x *Handle) (*Handle, error) {
	state, request, ok := l.asked(x)
	if !ok {
		return nil, errInput
	}
	n, ok := changeRequest(request)
	if !ok {
		return nil, errInput
	}
	for _, m := range state.states[1 : state.i+1] {
		if m.act == n {
			return l.handles[m.name], nil
		}
	}
	return nothing, nil
}

// put makes the next state, or says why there is none. It is given the present
// state, what the core put out, and every answer the core had to a read.
func (l *Log) put(x *Handle) (*Handle, error) {
	n, ok := whole(x.field("act"))
	by := x.str("by")
	if !ok || by == "" || len(x.Parts) < 2 {
		return nil, errInput
	}
	state, ok := l.states[x.Parts[0]]
	if !ok {
		return nil, errInput
	}
	out, err := readOutput(l.handles[x.Parts[1]])
	if err != nil {
		return nil, err
	}

	lastRead := map[string]Held{}
	for _, name := range x.Parts[2:] {
		answer := l.handles[name]
		places, _ := answer.Value.(object)
		for place, v := range places {
			if lastRead[place], err = heldIn(answer, v); err != nil {
				return nil, err
			}
		}
	}
	for _, place := range keys(lastRead) {
		if state.holds(place) != lastRead[place] {
			return failed(fmt.Sprintf("%s changed since it was read", place)), nil
		}
	}

	next := map[string]Held{}
	for _, given := range keys(out.put) {
		held := Held{out.put[given].handle, n}
		if earlier := out.put[given].act; earlier != nil {
			held.act = *earlier
		}
		if held.act < 0 || held.act > n {
			return failed(fmt.Sprintf("%s cannot be as act %d left it", given, held.act)), nil
		}
		place := strings.ReplaceAll(given, "*", fmt.Sprintf("#%d", n))
		if _, twice := next[place]; twice {
			return failed("two places come out as " + place), nil
		}
		if state.isNew(place) && (given == "" || length(given) > 100 || strings.Contains(given, "#")) {
			return failed(fmt.Sprintf("%q cannot be the name of a new place", given)), nil
		}
		if l.v2 != nil && l.v2.policy != nil && held.act != n && !state.produced(place, held) {
			return failed(fmt.Sprintf("%s was not left by act %d", place, held.act)), nil
		}
		next[place] = held
	}
	parts, changed := contents{}, object{}
	parts.index(state.name())
	for _, place := range keys(next) {
		was := parts.written(state.holds(place))
		changed[place] = list{was, parts.written(next[place])}
	}
	return handle(object{"act": num(n), "by": by, "put": changed}, parts.names...), nil
}

// Output is what a core put out: it asks, or it is done.
type Output struct {
	failed  bool
	ask     string
	memory  string
	request string
	put     map[string]Put
}

// Put is what a place is to hold, and the earlier act that left it so, nil being this one.
type Put struct {
	handle string
	act    *int
}

func readOutput(h *Handle) (o Output, err error) {
	v, _ := h.Value.(object)
	wrong := func(why string, args ...any) (Output, error) { return Output{}, fmt.Errorf(why, args...) }
	if v["failed"] != nil {
		return Output{failed: true}, nil
	}
	if has(v, "ask") {
		name, ok := v["ask"].(string)
		if !ok || len(h.Parts) != 2 {
			return wrong("an ask needs a name, a memory and a request")
		}
		return Output{ask: name, memory: h.Parts[0], request: h.Parts[1]}, nil
	}
	if !has(v, "done") && !has(v, "done", "put") {
		return wrong("it neither asks nor is done")
	}
	if len(v) == 1 {
		return Output{}, nil
	}
	puts, ok := v["put"].(object)
	if !ok {
		return wrong("put is not an object")
	}
	o.put = map[string]Put{}
	for _, place := range keys(puts) {
		index := puts[place]
		var p Put
		ok := true
		if pair, is := index.(list); is && len(pair) == 2 {
			var act int
			act, ok = whole(pair[1])
			index, p.act = pair[0], &act
		}
		var held bool
		if p.handle, held = part(h, index); !ok || !held {
			return wrong("what is put in %s is neither an index of a part nor [index, act]", place)
		}
		o.put[place] = p
	}
	return o, nil
}

// An explicit producer restores an actual earlier pair. A crossing number
// by itself (or zero with a value) cannot confer ownership.
func (s State) produced(place string, h Held) bool {
	if h.act == 0 {
		return h.handle == ""
	}
	for _, past := range s.held[place] {
		if past.Held == h && s.states[past.state].act == h.act {
			return true
		}
	}
	return false
}
