package images

import (
	"fmt"
	"reflect"
	"slices"

	"skyra/typesys-prototype/act"
	"skyra/typesys-prototype/experiment/node"
)

// Trace uses Studio's turn format without provider credentials or timestamps.
// A version 1 Studio journal predates images and has no ImageSHA256.
type Trace struct {
	Version     int
	Node        node.Node
	System      string
	ImageSHA256 string
	Turns       []Turn
}
type Turn struct {
	User       string
	Exchanges  []Exchange
	Calls      []Call
	Status     []act.Status
	Reply      string
	Dropped    int
	End        *act.End
	NoReceiver bool
}
type Exchange struct{ Delta, Response string }
type Call struct {
	Request node.Exec
	Result  node.Observation
}

func (r *Runtime) NewTrace() *Trace {
	n := r.n
	n.Executables = slices.Clone(n.Executables)
	n.Results = slices.Clone(n.Results)
	return &Trace{Version: 2, Node: n, System: r.system, ImageSHA256: r.hash}
}

// Record wraps a live driver. Failed turns are not appended.
func (t *Trace) Record(r *Runtime, input string, d Driver) (Result, error) {
	if t.Version != 2 || r.hash != t.ImageSHA256 || r.system != t.System || !reflect.DeepEqual(t.Node, r.n) {
		return Result{}, fmt.Errorf("trace belongs to another boot")
	}
	if len(t.Turns) != r.completed {
		return Result{}, fmt.Errorf("trace is out of sync with runtime")
	}
	turn := Turn{User: input, NoReceiver: d.Notify == nil}
	wrapped := d
	if d.Ask != nil {
		wrapped.Ask = func(system, delta string) (string, error) {
			raw, err := d.Ask(system, delta)
			turn.Exchanges = append(turn.Exchanges, Exchange{delta, raw})
			return raw, err
		}
	}
	if d.Exec != nil {
		wrapped.Exec = func(e node.Exec) node.Observation {
			o := d.Exec(e)
			turn.Calls = append(turn.Calls, Call{e, o})
			return o
		}
	}
	if d.Notify != nil {
		wrapped.Notify = func(s act.Status) {
			turn.Status = append(turn.Status, s)
			d.Notify(s)
		}
	}
	result, err := r.Run(input, wrapped)
	if err == nil {
		turn.Reply, turn.Dropped, turn.End = result.Message, result.Dropped, result.End
		t.Turns = append(t.Turns, turn)
	}
	return result, err
}

// Replay has no live driver. Regenerate all requests, observations of state
// and notifications, then compare before allowing another turn.
func (t *Trace) Replay(image Image, extra ...string) (*Runtime, error) {
	r, err := Boot(t.Node, image, extra...)
	if err != nil {
		return nil, err
	}
	switch t.Version {
	case 1:
		if t.ImageSHA256 != "" || image.Source != thinkSource {
			return nil, fmt.Errorf("expected a legacy Think journal")
		}
	case 2:
		if t.ImageSHA256 != r.hash || t.System != r.system {
			return nil, fmt.Errorf("image or system prompt mismatch")
		}
	default:
		return nil, fmt.Errorf("unsupported trace version %d", t.Version)
	}
	if len(t.Turns) == 0 {
		return nil, fmt.Errorf("empty trace")
	}
	for i, turn := range t.Turns {
		if err := r.replayTurn(turn, t.Version == 1); err != nil {
			return nil, fmt.Errorf("turn %d: %w", i+1, err)
		}
	}
	return r, nil
}

func (r *Runtime) replayTurn(t Turn, legacy bool) error {
	a, b, c := 0, 0, 0
	var mismatch error
	d := Driver{
		Ask: func(_, delta string) (string, error) {
			if mismatch != nil {
				return "", mismatch
			}
			if a >= len(t.Exchanges) || delta != t.Exchanges[a].Delta {
				return "", fmt.Errorf("model input %d diverged", a+1)
			}
			a++
			return t.Exchanges[a-1].Response, nil
		},
		Exec: func(e node.Exec) node.Observation {
			if b >= len(t.Calls) || !reflect.DeepEqual(e, t.Calls[b].Request) {
				mismatch = fmt.Errorf("exec %d diverged", b+1)
				return node.Observation{Exit: 1, Stderr: "replay mismatch"}
			}
			b++
			return t.Calls[b-1].Result
		},
		Notify: func(s act.Status) {
			if c >= len(t.Status) || s != t.Status[c] {
				mismatch = fmt.Errorf("status %d diverged", c+1)
			}
			c++
		},
	}
	if t.NoReceiver {
		d.Notify = nil
	}
	result, err := r.Run(t.User, d)
	if mismatch != nil {
		return mismatch
	}
	if err != nil {
		return err
	}
	if a != len(t.Exchanges) || b != len(t.Calls) || c != len(t.Status) {
		return fmt.Errorf("unconsumed events")
	}
	if result.Message != t.Reply || result.Dropped != t.Dropped || (!legacy && !reflect.DeepEqual(result.End, t.End)) {
		return fmt.Errorf("result diverged")
	}
	return nil
}
