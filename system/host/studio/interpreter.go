// Package studio adapts Studio's held-value library to system's deterministic
// interpreter contract. No provider or workspace handle enters this evaluator.
package studio

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	starjson "go.starlark.net/lib/json"
	"go.starlark.net/starlark"
	"skyra/system/kernel/process"
	tools "skyra/system/runtime/executables/studio"
	"skyra/typesys-prototype/act"
	guide "skyra/typesys-prototype/experiment/109-on-demand-help"
	writes "skyra/typesys-prototype/experiment/85-first-writes"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly"
)

//go:embed think.star
var thinkSource string

//go:embed editor.star
var editorSource string

type Definition struct {
	Mode  string
	Node  node.Node
	Human []string
}

type Turn struct {
	Text, Focus, Wake, Version string
	NativeGo                   bool
	Decisions                  []project.Decision
}

type evaluator struct {
	fd             int
	frame          *act.Frame
	session        act.Session
	user, cursor   int
	history        []process.Exchange
	pending        *process.Request
	current        Turn
	notices        act.Notifications
	end            *act.End
	system, prefix string
}
type yield struct{}

// Library callbacks use synchronous signatures. Unwind only our private
// suspension token, never a library fault. Resume reconstructs all locals.
func (e *evaluator) request(q process.Request) process.Outcome {
	if e.cursor == len(e.history) || e.history[e.cursor].Request != q {
		e.pending = &q
		panic(yield{})
	}
	out := e.history[e.cursor].Outcome
	e.cursor++
	return out
}

func encode(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func (d Definition) Resume(source, _ string, f process.Frame, _ int) (result process.End, err error) {
	e := &evaluator{history: f.History, fd: 3}
	defer func() {
		if v := recover(); v != nil {
			if _, ok := v.(yield); !ok {
				panic(v)
			}
			result.Request = e.pending
		}
		if e.cursor != len(e.history) {
			err = errors.New("Studio transcript mismatch")
		}
	}()
	human, err := capabilities.New(d.Human)
	if err != nil {
		return result, err
	}
	image := guide.Image(human)
	n := d.Node
	if d.Mode == "tree" {
		var slot treeSlot
		if err = json.Unmarshal([]byte(f.Intent), &slot); err != nil {
			return result, err
		}
		n = slot.Node
		e.fd = slot.FD
		for _, child := range slot.Children {
			answer := e.request(process.Request{Op: "call", Target: child})
			if answer.Error != "" {
				return process.End{Result: answer}, nil
			}
			n.Results = append(n.Results, answer.Value)
		}
	}
	if d.Mode == "think" {
		n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	}
	e.frame = node.Frame(n)
	if d.Mode != "act" && d.Mode != "tree" {
		e.frame.Author = d.Mode
	}
	if d.Mode == "think" {
		e.frame.Selection = &act.Selection{LocalInspection: true, OnDemand: true, Suites: image.Suites, Focus: ".", IntentReview: true, Ergonomics: true}
	}
	env := starlark.StringDict{"received_json": starlark.String(encode(n)), "json": starjson.Module}
	if d.Mode == "tree" {
		if n.Image == "think" {
			e.frame.Author = "think"
		}
		usage := readonly.Usage
		if slices.ContainsFunc(n.Executables, writes.IsWrite) {
			usage += " " + writes.Usage
		}
		env["usage"] = starlark.String(usage)
		env["library"] = starlark.String(act.Doc(e.frame))
		env["create_library"] = env["library"]
	}
	env["normalize"] = starlark.NewBuiltin("normalize", func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		var raw string
		if err := starlark.UnpackPositionalArgs("normalize", args, kw, 1, &raw); err != nil {
			return nil, err
		}
		text, err := image.Normalize(raw)
		if err != nil {
			return starlark.Tuple{starlark.None, starlark.String(err.Error())}, nil
		}
		return starlark.Tuple{starlark.String(text), starlark.None}, nil
	})
	for _, name := range []string{"declare", "remember", "state", "evaluate", "exec"} {
		env[name] = starlark.NewBuiltin(name, e.primitive)
	}
	thread := func() *starlark.Thread {
		t := &starlark.Thread{Name: "studio", Print: func(*starlark.Thread, string) {}}
		t.SetMaxExecutionSteps(act.MaxSteps)
		return t
	}
	globals, err := starlark.ExecFile(thread(), "studio.star", source, env)
	if err != nil {
		return result, err
	}
	e.system, _ = starlark.AsString(globals["system"])
	input := f.Input
	from := 1
	for turn := 1; ; turn++ {
		var in Turn
		if d.Mode == "tree" {
			in.Text = n.Goal
		} else if err = json.Unmarshal([]byte(input), &in); err != nil {
			return result, err
		}
		e.current = in
		if sel := e.frame.Selection; sel != nil {
			sel.RuntimeVersion = in.Version
			sel.NativeGo = in.NativeGo
			if in.Focus != "" {
				if !filepath.IsLocal(in.Focus) {
					return result, errors.New("invalid focus")
				}
				sel.Focus = filepath.Clean(in.Focus)
			}
		}
		if in.Wake != "" {
			e.prefix = "Runtime event. A tree commit was accepted. Continue within existing permissions. No new user message.\n"
		}
		if len(in.Decisions) > 0 {
			e.prefix += "Tree proposal decisions (data)\n" + encode(in.Decisions) + "\n"
		}
		e.notices = act.Notifications{Turn: turn, Emit: func(s act.Status) {
			e.request(process.Request{Op: "notify", Status: process.Status{Turn: s.Turn, Seq: s.Seq, Kind: s.Kind, Text: s.Text, Ref: s.Ref}})
		}}
		v, callErr := starlark.Call(thread(), globals["main"], starlark.Tuple{starlark.String(in.Text)}, nil)
		if callErr != nil && d.Mode != "think" {
			return process.End{Result: process.Outcome{Error: callErr.Error()}}, nil
		}
		if d.Mode == "tree" {
			if n.Image == "think" {
				result.Result.Value, _ = starlark.AsString(v)
			} else if e.end.Refusal != nil {
				result.Result.Error = e.end.Refusal.Error()
			} else if e.end.Kind != "done" {
				result.Result.Error = "Act ended with " + e.end.Kind
			} else {
				result.Result.Value = strings.Join(e.frame.Returned, "\n")
			}
			return result, nil
		}
		ev := event{Dropped: e.notices.Dropped}
		if d.Mode == "think" {
			ev.Kind = "reply"
			if callErr != nil {
				// A recorded failure ends the turn. Preserve the REPL and let the
				// human choose what to send next without repeating any tool calls.
				ev.Exit = 1
				ev.Text = "Turn failed. " + callErr.Error()
			} else {
				ev.Text, _ = starlark.AsString(v)
			}
			ev.Context = capture(e, from, turn)
			from = e.frame.Next
		} else {
			if e.end.Refusal != nil {
				return process.End{Result: process.Outcome{Error: fmt.Sprintf("line %d · %s", e.end.Line, e.end.Refusal)}}, nil
			}
			ev.Kind = "end"
			ev.Text = e.end.Kind
			ev.Output = e.end.Final
			if d.Mode == "human" {
				if len(e.frame.Returned) > 0 {
					ev.Output = strings.Join(e.frame.Returned, "\n") + "\n" + ev.Output
				}
				ev.Output += fmt.Sprintf("\nNext reference $%d", e.frame.Next)
			}
		}
		e.request(process.Request{Op: "reply", Value: encode(ev)})
		if d.Mode == "act" {
			return result, nil
		}
		input = e.request(process.Request{Op: "receive", Target: "turn"}).Value
	}
}

func (e *evaluator) observe(x node.Exec) node.Observation {
	call := tools.Call{Exec: x, Native: e.current.NativeGo}
	if len(x.Argv) > 1 && x.Argv[0] == "conversion" && x.Argv[1] == "pending" {
		for n, v := range e.frame.Held {
			m, _ := v.(map[string]any)
			a, _ := m["argv"].([]any)
			if len(a) == 2 && a[0] == "conversion" && a[1] == "propose" {
				if call.Receipts == nil {
					call.Receipts = map[int]any{}
				}
				call.Receipts[n] = m
			}
		}
	}
	out := e.request(process.Request{Op: "studio." + x.Argv[0], FD: e.fd, Value: encode(call)})
	var obs node.Observation
	if out.Error != "" {
		return node.Observation{Exit: 1, Stderr: out.Error}
	}
	if err := json.Unmarshal([]byte(out.Value), &obs); err != nil {
		return node.Observation{Exit: 1, Stderr: err.Error()}
	}
	return obs
}

func (e *evaluator) primitive(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var text string
	if b.Name() == "state" {
		return e.delta(e.frame.Next, nil), nil
	}
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kw, 1, &text); err != nil {
		return nil, err
	}
	switch b.Name() {
	case "declare":
		e.session.Declare(text)
		return starlark.None, nil
	case "remember":
		e.user = e.frame.Next
		e.frame.Held[e.user] = text
		e.frame.Next++
		return e.delta(e.user, nil), nil
	case "exec":
		o := e.request(process.Request{Op: "model", System: e.system, Value: e.prefix + text})
		e.prefix = ""
		if o.Error != "" {
			return nil, errors.New(o.Error)
		}
		return starlark.String(o.Value), nil
	case "evaluate":
		from := e.frame.Next
		e.end = node.EvaluateSession(&e.session, e.frame, text, e.observe, &e.notices)
		return e.delta(from, e.end), nil
	}
	return nil, errors.New("invalid image primitive")
}

// Keep the provider prefix stable. Only newly held values and the active
// state are passed back to the image.
func (r *evaluator) delta(from int, end *act.End) starlark.String {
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
