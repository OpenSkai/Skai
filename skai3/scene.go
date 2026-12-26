package main

import (
	"errors"
	"fmt"
)

// Scene is what an actor saw when it began a gesture: a state, how it was shown, and what
// else the actor had made that was not in that state yet.
type Scene struct {
	state   string
	pending []string // request ids
}

// readScene reads {"scene": {"view", "brush"}, "pending": [request ids]} and its one part.
func readScene(h *Handle) (s Scene, err error) {
	v, _ := h.Value.(object)
	scene, _ := v["scene"].(object)
	var ok bool
	if s.pending, ok = names(v["pending"]); !ok || !has(v, "scene", "pending") || !has(scene, "view", "brush") {
		return s, errors.New(`the value of a scene is {"scene": {"view", "brush"}, "pending": [request ids]}`)
	}
	if len(h.Parts) != 1 {
		return s, errors.New("the one part of a scene is the state that was shown")
	}
	s.state = h.Parts[0]
	return s, nil
}

// waitsFor checks what a scene says is pending, for a new act by somebody on a core. What is
// not in the log may have been refused or never have arrived.
func (l *Log) waitsFor(s Scene, id, by, core string) error {
	twice := map[string]bool{id: true}
	for _, other := range s.pending {
		if !isID(other) {
			return errors.New("what is pending is not a request id")
		}
		if twice[other] {
			return fmt.Errorf("%.80q is pending twice, or is this act", other)
		}
		twice[other] = true
		n := l.acts[other]
		if n == 0 {
			continue
		}
		if state, ok := l.sceneOf(n); !ok || l.by(n) != by || state.core != core {
			return fmt.Errorf("%.80q is pending, and is not an act of %s on %s", other, by, core)
		}
	}
	return nil
}

// sceneOf is the state that an act was made from.
func (l *Log) sceneOf(act int) (State, bool) {
	if act == 0 || kind(l.handles[l.at(act).F]) != "actor" {
		return State{}, false
	}
	scene, err := readScene(l.handles[l.at(act).X])
	if err != nil {
		return State{}, false
	}
	state, ok := l.states[scene.state]
	return state, ok
}
