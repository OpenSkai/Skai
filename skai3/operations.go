package main

import (
	"errors"
	"fmt"
	"strings"
)

// Everything here is a function of a handle and of what the log says about the
// handles in it, so verify can run it again.

var errInput = errors.New("this is not what the operation is given")

// run gives x to f, one of the supervisor's own operations that repeat themselves.
func (l *Log) run(f, x *Handle) (z *Handle, err error) {
	switch kind(f) {
	case "session":
		z = actor(x.str("to"))
	case "look":
		z, err = l.look(x)
	case "read":
		z, err = l.read(x)
	case "seen":
		z, err = l.seen(x)
	case "change":
		z, err = l.change(x)
	case "put":
		z, err = l.put(x)
	case "authority":
		z, err = l.authority(x)
	default:
		err = errors.New("it cannot be run again")
	}
	return z, err
}

// viewInput is what look is given: whom to show a state.
func viewInput(to string, follow bool, states ...string) *Handle {
	return handle(object{"to": to, "version": 1.0, "follow": follow}, states...)
}

func (l *Log) look(x *Handle) (*Handle, error) {
	if len(x.Parts) == 0 {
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

func readRequest(h *Handle) ([]string, bool) { return placesIn(h, "read") }
func seenRequest(h *Handle) ([]string, bool) { return placesIn(h, "seen") }

func placesIn(h *Handle, key string) ([]string, bool) {
	o, _ := h.Value.(object)
	places, ok := names(o[key])
	return places, ok && len(o) == 1
}

func changeRequest(h *Handle) (int, bool) {
	o, _ := h.Value.(object)
	n, ok := whole(o["change"])
	return n, ok && len(o) == 1
}

// read says what places hold now.
func (l *Log) read(x *Handle) (*Handle, error) {
	state, request, ok := l.asked(x)
	if !ok {
		return nil, errInput
	}
	places, ok := readRequest(request)
	if !ok {
		return nil, errInput
	}
	return state.answer(places), nil
}

// seen says what places held in the scene of an act.
func (l *Log) seen(x *Handle) (*Handle, error) {
	if len(x.Parts) != 2 {
		return nil, errInput
	}
	scene, err := readScene(l.handles[x.Parts[0]])
	state, isState := l.states[scene.state]
	places, ok := seenRequest(l.handles[x.Parts[1]])
	if err != nil || !isState || !ok {
		return nil, errInput
	}
	return state.answer(places), nil
}

// answer says what these places hold in this state.
func (s State) answer(places []string) *Handle {
	held := map[string]Held{}
	for _, place := range places {
		held[place] = s.holds(place)
	}
	value, parts := object{}, contents{}
	for _, place := range keys(held) {
		value[place] = parts.written(held[place])
	}
	return handle(value, parts.names...)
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

// authority decides what an actor may do, by the configuration it is given.
func (l *Log) authority(x *Handle) (*Handle, error) {
	if len(x.Parts) < 2 || l.configs[x.Parts[0]] == nil {
		return nil, errInput
	}
	config, by := l.configs[x.Parts[0]], x.str("actor")
	if core := x.str("edit"); core != "" {
		n, ok := whole(x.field("act"))
		state, isState := l.states[x.Parts[1]]
		if len(x.Parts) != 3 || !ok || !isState {
			return nil, errInput
		}
		out, err := readOutput(l.handles[x.Parts[2]])
		if err != nil {
			return nil, err
		}
		theirs := state.others(out, n, by)
		if !config.edits[grant{by, core}] {
			return failed(fmt.Sprintf("%s was not granted to change what others left in %s: %.200s", by, core, strings.Join(theirs, ", "))), nil
		}
		return handle(object{"granted": texts(theirs)}), nil
	}
	name, isName := x.field("asked").(string)
	ask, isNumber := whole(x.field("ask"))
	command := config.commands[grant{by, name}]
	switch {
	case !isName || !isNumber || len(x.Parts) != 2:
		return nil, errInput
	case ask > maxAsks:
		return failed(fmt.Sprintf("it asked more than %d times", maxAsks)), nil
	case operations[name]:
		return handle(object{"denied": "this makes no sense to " + name}), nil
	case command == "":
		return handle(object{"denied": fmt.Sprintf("%s was not granted %s", by, name)}), nil
	}
	return handle(object{"granted": name}, command), nil
}

// place is the name of a place that act n puts, from the name that a core gives it.
func place(given string, n int) string { return strings.ReplaceAll(given, "*", at(n)) }

// at is what * stands for in what act n puts.
func at(n int) string { return fmt.Sprintf("#%d", n) }

// puts is what a place is to hold after act n.
func (p Put) puts(n int) Held {
	if p.act != nil {
		return Held{p.handle, *p.act}
	}
	return Held{p.handle, n}
}

// others lists the places that would change after act n by somebody, and that somebody
// else's act left as they are, in key order.
func (s State) others(out Output, n int, by string) []string {
	theirs := map[string]bool{}
	for given, p := range out.put {
		held := s.holds(place(given, n))
		if held != p.puts(n) && held.act != 0 && s.actors[held.act] != by {
			theirs[place(given, n)] = true
		}
	}
	return keys(theirs)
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
		held, place := out.put[given].puts(n), place(given, n)
		if held.act != n && !state.everHeld(place, held) {
			return failed(fmt.Sprintf("act %d did not leave %s so", held.act, given)), nil
		}
		if _, twice := next[place]; twice {
			return failed("two places come out as " + place), nil
		}
		if state.isNew(place) && (given == "" || length(given) > 100 || strings.Contains(given, "#")) {
			return failed(fmt.Sprintf("%q cannot be the name of a new place", given)), nil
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
