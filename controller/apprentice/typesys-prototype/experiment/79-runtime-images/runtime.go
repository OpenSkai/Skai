// Package images boots a trusted Starlark controller over a Skyra node.
// The image and the programs it evaluates have separate interpreters.
package images

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"

	starlarkjson "go.starlark.net/lib/json"
	"go.starlark.net/starlark"

	"skyra/typesys-prototype/act"
	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly"
)

//go:embed images/think.star
var thinkSource string

//go:embed images/act.star
var actSource string

// Image is trusted application code. Never take it from a model or workspace.
type Image struct{ Name, Source string }

func Think() Image { return Image{"think", thinkSource} }
func Act() Image   { return Image{"act", actSource} }

// Driver provides the only connections to the outside world.
type Driver struct {
	Ask    func(system, delta string) (string, error)
	Exec   func(node.Exec) node.Observation
	Notify func(act.Status)
}

type Result struct {
	Message string
	End     *act.End
	Dropped int
}

// Runtime has one serial owner. An interrupted image must be freshly booted
// and replayed before continuing, since its interpreter may have advanced.
type Runtime struct {
	n               node.Node
	main            starlark.Callable
	system, hash    string
	frame           *act.Frame
	session         *act.Session
	user, turn      int
	completed       int
	running, failed bool
}

func (r *Runtime) System() string      { return r.system }
func (r *Runtime) ImageSHA256() string { return r.hash }

// Boot installs identical primitives in every image. Initialization can
// compose a prompt but has no driver and cannot request any effects.
func Boot(n node.Node, image Image) (*Runtime, error) {
	for _, name := range n.Executables {
		if !readonly.Allowed(name) {
			return nil, fmt.Errorf("unknown read-only executable %q", name)
		}
	}
	n.Executables = slices.Clone(n.Executables)
	r := &Runtime{n: n, hash: fmt.Sprintf("%x", sha256.Sum256([]byte(image.Source)))}
	r.reset()
	raw, err := json.Marshal(n)
	if err != nil {
		return nil, err
	}
	env := starlark.StringDict{
		"received_json": starlark.String(raw),
		"library":       starlark.String(act.Doc(r.frame)),
		"usage":         starlark.String(readonly.Usage),
		"json":          starlarkjson.Module,
	}
	for _, name := range []string{"remember", "fresh", "state", "ask", "evaluate"} {
		env[name] = starlark.NewBuiltin(name, primitive)
	}
	globals, err := starlark.ExecFile(imageThread(), image.Name+".star", image.Source, env)
	if err != nil {
		return nil, err
	}
	sys, ok := starlark.AsString(globals["system"])
	if !ok {
		return nil, errors.New("image must define a system string")
	}
	r.system = sys
	r.main, ok = globals["main"].(starlark.Callable)
	if !ok {
		return nil, errors.New("image must define main(input)")
	}
	return r, nil
}

func imageThread() *starlark.Thread {
	t := &starlark.Thread{Name: "image", Print: func(*starlark.Thread, string) {}}
	t.SetMaxExecutionSteps(act.MaxSteps)
	return t
}

func (r *Runtime) reset() {
	r.frame = node.Frame(r.n)
	r.session = &act.Session{}
	r.user = 0
	r.turn = 0
}

// Snapshot returns the current frame for inspection after Run. Treat the
// nested values as immutable, just like held observations.
func (r *Runtime) Snapshot() *act.Frame {
	f := *r.frame
	f.Held = maps.Clone(f.Held)
	f.Tools = maps.Clone(f.Tools)
	f.Flags = maps.Clone(f.Flags)
	return &f
}

type invocation struct {
	*Runtime
	driver  Driver
	end     *act.End
	notices act.Notifications
}

func (r *Runtime) Run(input string, d Driver) (Result, error) {
	if r.failed || r.running {
		return Result{}, errors.New("runtime busy or interrupted")
	}
	r.running = true
	defer func() { r.running = false }()
	r.turn++
	inv := &invocation{Runtime: r, driver: d, notices: act.Notifications{Turn: r.turn, Emit: d.Notify}}
	thread := imageThread()
	thread.SetLocal("invocation", inv)
	value, err := starlark.Call(thread, r.main, starlark.Tuple{starlark.String(input)}, nil)
	if err != nil {
		r.failed = true
		return Result{}, err
	}
	var msg string
	if value != starlark.None {
		var ok bool
		msg, ok = starlark.AsString(value)
		if !ok {
			r.failed = true
			return Result{}, errors.New("image must return text or None")
		}
	}
	r.completed++
	return Result{Message: msg, End: inv.end, Dropped: inv.notices.Dropped}, nil
}

func primitive(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	inv, ok := thread.Local("invocation").(*invocation)
	if !ok {
		return nil, errors.New("image operations require main(input)")
	}
	name := b.Name()
	var text string
	if name == "fresh" || name == "state" {
		if len(args)+len(kwargs) != 0 {
			return nil, fmt.Errorf("%s takes no arguments", name)
		}
	} else if err := starlark.UnpackPositionalArgs(name, args, kwargs, 1, &text); err != nil {
		return nil, err
	}
	switch name {
	case "fresh":
		inv.reset()
		inv.turn = 1
		inv.notices.Turn = 1
		inv.end = nil
		return starlark.None, nil
	case "remember":
		inv.user = inv.frame.Next
		inv.frame.Held[inv.user] = text
		inv.frame.Next++
		return inv.delta(inv.user, nil), nil
	case "state":
		return inv.delta(inv.frame.Next, nil), nil
	case "ask":
		if inv.driver.Ask == nil {
			return nil, errors.New("no model driver")
		}
		raw, err := inv.driver.Ask(inv.system, text)
		if err != nil {
			return nil, err
		}
		return starlark.String(raw), nil
	case "evaluate":
		from := inv.frame.Next
		if inv.driver.Exec == nil {
			return nil, errors.New("no exec driver")
		}
		inv.end = node.EvaluateSession(inv.session, inv.frame, text, inv.driver.Exec, &inv.notices)
		return inv.delta(from, inv.end), nil
	}
	return nil, fmt.Errorf("unknown primitive %s", name)
}

// Keep the provider prefix stable. Only newly held values and the active
// state are passed back to the image.
func (r *Runtime) delta(from int, end *act.End) starlark.String {
	values := map[int]any{}
	for i := from; i < r.frame.Next; i++ {
		if v, ok := r.frame.Held[i]; ok {
			values[i] = v
		}
	}
	data, _ := json.Marshal(struct {
		Held map[int]any `json:"held"`
		End  *act.End    `json:"program_end,omitempty"`
	}{values, end})
	return starlark.String(fmt.Sprintf("%s\nActive state: cwd=%q variables=%v user=$%d next=$%d", data, r.frame.WorkingDirectory, r.session.Names(), r.user, r.frame.Next))
}
