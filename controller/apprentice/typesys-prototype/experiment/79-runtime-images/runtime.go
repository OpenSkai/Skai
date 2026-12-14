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
	"path/filepath"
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
type Image struct {
	Suites       map[string][]string
	Name, Source string
	// Normalize is a pure, deterministic codec available only to the image.
	Normalize func(string) (string, error)
}

func Think() Image { return Image{Name: "think", Source: thinkSource} }
func Act() Image   { return Image{Name: "act", Source: actSource} }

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
	n                    node.Node
	main                 starlark.Callable
	system, hash, author string
	frame                *act.Frame
	session              *act.Session
	user, turn           int
	completed            int
	running, failed      bool
}

// SetVersion records the worker that runs this turn, including during replay.
func (r *Runtime) SetVersion(version string) {
	if s := r.frame.Selection; s != nil {
		s.RuntimeVersion = version
	}
}

func (r *Runtime) SetNativeGo(enabled bool) {
	if s := r.frame.Selection; s != nil {
		s.NativeGo = enabled
	}
}

// SetFocus applies a recorded Plan handoff at a turn boundary.
func (r *Runtime) SetFocus(path string) error {
	if path == "" {
		return nil
	}
	if r.frame.Selection == nil || !filepath.IsLocal(path) {
		return fmt.Errorf("invalid project focus")
	}
	r.frame.Selection.Focus = filepath.Clean(path)
	return nil
}

func (r *Runtime) System() string      { return r.system }
func (r *Runtime) ImageSHA256() string { return r.hash }

// Additional executable names come from the trusted driver, never from the node.
// Boot installs identical primitives in every image. Initialization can
// compose a prompt but has no driver and cannot request any effects.
func Boot(n node.Node, image Image, extra ...string) (*Runtime, error) {
	if n.Image != "" && n.Image != image.Name {
		return nil, fmt.Errorf("node requests image %q, got %q", n.Image, image.Name)
	}
	for _, name := range n.Executables {
		if !readonly.Allowed(name) && !slices.Contains(extra, name) {
			return nil, fmt.Errorf("unknown read-only executable %q", name)
		}
	}
	n.Executables = slices.Clone(n.Executables)
	n.Results = slices.Clone(n.Results)
	r := &Runtime{n: n, hash: fmt.Sprintf("%x", sha256.Sum256([]byte(image.Source)))}
	r.reset()
	raw, err := json.Marshal(n)
	if err != nil {
		return nil, err
	}
	creating := *r.frame
	creating.Author = image.Name
	env := starlark.StringDict{
		"create_library": starlark.String(act.Doc(&creating)),
		"received_json":  starlark.String(raw),
		"library":        starlark.String(act.Doc(r.frame)),
		"usage":          starlark.String(readonly.Usage),
		"json":           starlarkjson.Module,
	}
	for _, name := range []string{"declare", "remember", "fresh", "state", "ask", "evaluate"} {
		env[name] = starlark.NewBuiltin(name, primitive)
	}
	if image.Normalize != nil {
		env["normalize"] = starlark.NewBuiltin("normalize", func(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
			var raw string
			if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 1, &raw); err != nil {
				return nil, err
			}
			text, err := image.Normalize(raw)
			if err != nil {
				return starlark.Tuple{starlark.None, starlark.String(err.Error())}, nil
			}
			return starlark.Tuple{starlark.String(text), starlark.None}, nil
		})
	}
	globals, err := starlark.ExecFile(imageThread(), image.Name+".star", image.Source, env)
	if err != nil {
		return nil, err
	}
	sys, ok := starlark.AsString(globals["system"])
	if !ok {
		return nil, errors.New("image must define a system string")
	}
	if value, exists := globals["context"]; exists {
		rule, ok := starlark.AsString(value)
		if !ok || (rule != "create" && rule != "derive") {
			return nil, errors.New("image context must be create or derive")
		}
		if rule == "create" {
			if image.Name == "" {
				return nil, errors.New("creating image needs an author")
			}
			r.author = image.Name
			r.frame.Author = r.author
		}
	}
	if globals["selective"] == starlark.True && image.Name == "think" {
		r.frame.Selection = &act.Selection{LocalInspection: globals["local_inspection"] == starlark.True, OnDemand: globals["on_demand"] == starlark.True, Suites: image.Suites, Focus: ".", IntentReview: globals["intent_review"] == starlark.True, Ergonomics: globals["ergonomics"] == starlark.True, Legacy: globals["bounded_pages"] != starlark.True}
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
	r.frame.Author = r.author
	r.session = &act.Session{}
	r.user = 0
	r.turn = 0
}

// Snapshot returns the current frame for inspection after Run. Treat the
// nested values as immutable, just like held observations.
func (r *Runtime) Snapshot() *act.Frame {
	f := *r.frame
	f.Returned = slices.Clone(f.Returned)
	f.Held = maps.Clone(f.Held)
	f.Authored = maps.Clone(f.Authored)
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
	case "declare":
		inv.session.Declare(text)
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
	authors := map[int]string{}
	for i := from; i < r.frame.Next; i++ {
		if v, ok := r.frame.Held[i]; ok {
			values[i] = v
			if end != nil && r.frame.Selection != nil {
				values[i] = r.frame.Selection.Project(i, v)
			}
			if author := r.frame.Authored[i]; author != "" {
				authors[i] = author
			}
		}
	}
	var pages []any
	focus := ""
	if sel := r.frame.Selection; sel != nil {
		focus = fmt.Sprintf(" focus=%q", sel.Focus)
		if sel.RuntimeVersion != "" {
			focus += fmt.Sprintf(" runtime.version=%q", sel.RuntimeVersion)
		}
		if sel.OnDemand {
			focus += fmt.Sprintf(" runtime.native_go=%t", sel.NativeGo)
		}
		if end != nil {
			pages = sel.Pages()
			copy := *end
			copy.Steps = nil
			copy.Final = ""
			end = &copy
		}
	}
	encode := json.Marshal
	if s := r.frame.Selection; s != nil && !s.Legacy {
		encode = act.ModelJSON
	}
	data, _ := encode(struct {
		Held    map[int]any    `json:"held"`
		Authors map[int]string `json:"authored,omitempty"`
		End     *act.End       `json:"program_end,omitempty"`
		Pages   []any          `json:"inspected,omitempty"`
	}{values, authors, end, pages})
	if sel := r.frame.Selection; sel != nil && sel.OnDemand && end != nil {
		if sel.Hint != "" {
			data = append(data, "\n"+sel.Hint...)
		}
		if end.Calls >= act.MaxCalls-2 {
			data = append(data, "\nThe last program nearly exhausted its calls. Check runtime.remaining_calls in loops. The next program starts fresh."...)
		}
	}
	return starlark.String(fmt.Sprintf("%s\nActive state: cwd=%q variables=%v user=$%d next=$%d", data, r.frame.WorkingDirectory, r.session.Names(), r.user, r.frame.Next) + focus)
}

// Bindings snapshots globals after a completed program.
func (r *Runtime) Bindings() []act.Binding { return r.session.Bindings() }

// ReplayWith runs a recorded turn using the original trusted controller while
// retaining the conversation's frame and globals for subsequent turns.
func (r *Runtime) ReplayWith(old *Runtime, input string, d Driver) (Result, error) {
	// Older images may have a different set of interpreter tools.
	selection := r.frame.Selection
	r.frame.Selection = old.frame.Selection
	if selection != nil && old.frame.Selection != nil {
		old.frame.Selection.Focus = selection.Focus
		old.frame.Selection.RuntimeVersion = selection.RuntimeVersion
		old.frame.Selection.NativeGo = selection.NativeGo
		defer func() { selection.Focus = old.frame.Selection.Focus }()
	}
	defer func() { r.frame.Selection = selection }()
	tools, flags, received := r.frame.Tools, r.frame.Flags, r.frame.Held[1]
	r.frame.Tools, r.frame.Flags, r.frame.Held[1] = old.frame.Tools, old.frame.Flags, old.frame.Held[1]
	defer func() { r.frame.Tools, r.frame.Flags, r.frame.Held[1] = tools, flags, received }()
	main, author, system := r.main, r.author, r.system
	r.main, r.author, r.system = old.main, old.author, old.system
	r.frame.Author = r.author
	defer func() { r.main, r.author, r.system = main, author, system; r.frame.Author = author }()
	return r.Run(input, d)
}
