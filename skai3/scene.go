package main

import "errors"

// actState resolves the installed state for an act. Legacy inputs are state
// handles themselves. Older acts can still be referenced after a new boot.
func (l *Log) actState(x *Handle) (State, bool) {
	if x == nil {
		return State{}, false
	}
	state, ok := l.states[x.Name]
	if ok || l.v2 == nil || !l.v2.scenes {
		return state, ok
	}
	if len(x.Parts) != 1 {
		return State{}, false
	}
	state, ok = l.states[x.Parts[0]]
	return state, ok
}

// Check before recording and again when opening or verifying. Only already
// recorded acts can be predecessors. Submission order fixes their order here.
func (l *Log) validateAct(c Crossing, x, z *Handle) error {
	v := l.v2
	state, ok := l.actState(x)
	b := v.sessions[c.Session]
	if !ok || state.core != v.core || v.live(c.Receiving) == nil || !b.matches(c.Delivery, state.name()) || b.actor != v.actor || b.core != v.core || z == nil || c.OmittedParts && len(z.Parts) != 0 || c.F != actor(v.actor).Name || c.After != 0 || !validID(c.ID) {
		return errors.New("invalid act binding or delivery")
	}
	if !v.scenes {
		if c.Session != c.Receiving || c.Dependencies != nil || c.OmittedParts {
			return errors.New("invalid legacy act")
		}
		return nil
	}
	value, _ := x.Value.(object)
	scene, _ := value["scene"].(object)
	_, view := scene["view"].(object)
	_, brush := scene["brush"].(object)
	pending, ids := names(value["pending"])
	if !has(value, "scene", "pending") || !has(scene, "view", "brush") || (!view && scene["view"] != nil) || !brush || !ids {
		return errors.New("invalid scene")
	}
	if err := l.predecessors(c, pending, false); err != nil {
		return err
	}
	return l.predecessors(c, c.Dependencies, true)
}

func (l *Log) predecessors(c Crossing, ids []string, required bool) error {
	last := 0
	for _, id := range ids {
		n := l.acts[id]
		if n <= last || id == c.ID || l.at(n).F != c.F {
			return errors.New("invalid pending act or order")
		}
		prior, ok := l.actState(l.handles[l.at(n).X])
		if !ok || prior.core != l.v2.core {
			return errors.New("invalid pending core")
		}
		if required {
			a := l.answer(n)
			if a["state"] == nil {
				return errors.New("dependency has no committed change")
			}
		}
		last = n
	}
	return nil
}
