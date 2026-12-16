// Package isolated runs a trusted Starlark image once, in its own session,
// for the reconstruction writer and the judge. It replaces the parts of
// experiment 79's image runtime those callers used: one Boot and one Run,
// with no replay, tracing or selective context.
package isolated

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	starlarkjson "go.starlark.net/lib/json"
	"go.starlark.net/starlark"

	"skyra/system/image/studio/act"
	"skyra/system/runtime/executables/studio/readonly"
)

// Image is trusted application code. Never take it from a model or workspace.
type Image struct{ Name, Source string }

// Driver provides the only connections to the outside world.
type Driver struct {
	Ask  func(system, delta string) (string, error)
	Exec func(act.Exec) act.Observation
}

type Result struct {
	Message string
	End     *act.End
}

type invocation struct {
	frame   *act.Frame
	session *act.Session
	driver  Driver
	system  string
	user    int
	end     *act.End
	notices act.Notifications
}

// Run boots image over the entry and calls main(input) once. extra names
// executables beyond the read-only dialect that the caller will serve.
func Run(n act.Entry, results []string, image Image, input string, d Driver, extra ...string) (Result, error) {
	if n.Image != "" && n.Image != image.Name {
		return Result{}, fmt.Errorf("node requests image %q, got %q", n.Image, image.Name)
	}
	for _, name := range n.Executables {
		if !readonly.Allowed(name) && !slices.Contains(extra, name) {
			return Result{}, fmt.Errorf("unknown read-only executable %q", name)
		}
	}
	raw, err := json.Marshal(act.Received(n, results))
	if err != nil {
		return Result{}, err
	}
	inv := &invocation{frame: act.NewFrame(n, results), session: &act.Session{}, driver: d, notices: act.Notifications{Turn: 1}}
	creating := *inv.frame
	creating.Author = image.Name
	env := starlark.StringDict{
		"create_library": starlark.String(act.Doc(&creating)),
		"received_json":  starlark.String(raw),
		"library":        starlark.String(act.Doc(inv.frame)),
		"usage":          starlark.String(readonly.Usage),
		"json":           starlarkjson.Module,
	}
	for _, name := range []string{"declare", "remember", "fresh", "state", "ask", "evaluate"} {
		env[name] = starlark.NewBuiltin(name, primitive)
	}
	globals, err := starlark.ExecFile(thread(), image.Name+".star", image.Source, env)
	if err != nil {
		return Result{}, err
	}
	sys, ok := starlark.AsString(globals["system"])
	if !ok {
		return Result{}, errors.New("image must define a system string")
	}
	author := ""
	if value, exists := globals["context"]; exists {
		rule, ok := starlark.AsString(value)
		if !ok || (rule != "create" && rule != "derive") {
			return Result{}, errors.New("image context must be create or derive")
		}
		if rule == "create" {
			author = image.Name
			inv.frame.Author = author
		}
	}
	inv.system = sys
	main, ok := globals["main"].(starlark.Callable)
	if !ok {
		return Result{}, errors.New("image must define main(input)")
	}
	t := thread()
	t.SetLocal("invocation", inv)
	t.SetLocal("entry", fresh{n, results, author})
	value, err := starlark.Call(t, main, starlark.Tuple{starlark.String(input)}, nil)
	if err != nil {
		return Result{}, err
	}
	var msg string
	if value != starlark.None {
		if msg, ok = starlark.AsString(value); !ok {
			return Result{}, errors.New("image must return text or None")
		}
	}
	return Result{Message: msg, End: inv.end}, nil
}

type fresh struct {
	entry   act.Entry
	results []string
	author  string
}

func thread() *starlark.Thread {
	t := &starlark.Thread{Name: "image", Print: func(*starlark.Thread, string) {}}
	t.SetMaxExecutionSteps(act.MaxSteps)
	return t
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
		f := thread.Local("entry").(fresh)
		inv.frame = act.NewFrame(f.entry, f.results)
		inv.frame.Author = f.author
		inv.session = &act.Session{}
		inv.user = 0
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
		inv.end = act.EvaluateSession(inv.session, inv.frame, text, inv.driver.Exec, &inv.notices)
		return inv.delta(from, inv.end), nil
	}
	return nil, fmt.Errorf("unknown primitive %s", name)
}

// delta passes newly held values and the active state back to the image.
func (inv *invocation) delta(from int, end *act.End) starlark.String {
	values := map[int]any{}
	authors := map[int]string{}
	for i := from; i < inv.frame.Next; i++ {
		if v, ok := inv.frame.Held[i]; ok {
			values[i] = v
			if author := inv.frame.Authored[i]; author != "" {
				authors[i] = author
			}
		}
	}
	data, _ := json.Marshal(struct {
		Held    map[int]any    `json:"held"`
		Authors map[int]string `json:"authored,omitempty"`
		End     *act.End       `json:"program_end,omitempty"`
	}{values, authors, end})
	return starlark.String(fmt.Sprintf("%s\nActive state: cwd=%q variables=%v user=$%d next=$%d", data, inv.frame.WorkingDirectory, inv.session.Names(), inv.user, inv.frame.Next))
}
