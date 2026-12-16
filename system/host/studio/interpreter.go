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
	"skyra/system/image/studio/act"
	"skyra/system/kernel/process"
	tools "skyra/system/runtime/executables/studio"
	"skyra/system/runtime/executables/studio/conversion"
	writes "skyra/system/runtime/executables/studio/writes"
	project "skyra/system/runtime/project"

	"skyra/system/runtime/executables/studio/readonly"
)

//go:embed think.star
var thinkSource string

//go:embed editor.star
var editorSource string

type Definition struct {
	Mode  string
	Node  act.Entry
	Human []string
}

type Turn struct {
	Text, Focus, Wake, Version string
	NativeGo                   bool
	Decisions                  []project.Decision
}

type evaluator struct {
	fd             int
	root           string // absolute directory bound to fd
	workspace      string // absolute directory the program's paths are relative to
	frame          *act.Frame
	session        act.Session
	user           int
	conduit        *process.Conduit
	current        Turn
	notices        act.Notifications
	end            *act.End
	system, prefix string
}
type yield struct{}

// Library callbacks use synchronous signatures, so request blocks in the
// evaluator's goroutine until the core answers. A rebuild that diverges from
// the transcript, or a stopped evaluator, unwinds with our private token,
// never a library fault.
func (e *evaluator) request(q process.Request) process.Outcome {
	out, err := e.conduit.Ask(q)
	if err != nil {
		panic(yield{})
	}
	return out
}

func encode(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

var errTranscript = errors.New("Studio transcript mismatch")

// Start prepares a live evaluator for a Studio frame.
func (d Definition) Start(source, _ string, f process.Frame, _ int) (process.Evaluator, error) {
	return process.Live(f, errTranscript, func(c *process.Conduit) (process.End, error) { return d.evaluate(source, c) }), nil
}

// Resume rebuilds the frame's evaluator, runs it to its next end and stops it.
func (d Definition) Resume(source, dir string, f process.Frame, steps int) (process.End, error) {
	ev, err := d.Start(source, dir, f, steps)
	if err != nil {
		return process.End{}, err
	}
	defer ev.Stop()
	return ev.Next(f)
}

func (d Definition) evaluate(source string, c *process.Conduit) (result process.End, err error) {
	f := c.Frame()
	e := &evaluator{conduit: c, fd: 3, root: d.Node.Directory, workspace: d.Node.Directory}
	defer func() {
		if v := recover(); v != nil {
			if _, ok := v.(yield); !ok {
				panic(v)
			}
			result, err = process.End{}, errTranscript
		}
	}()
	human, err := Commands(d.Human)
	if err != nil {
		return result, err
	}
	n := d.Node
	var results []string
	if d.Mode == "tree" {
		var slot treeSlot
		if err = json.Unmarshal([]byte(f.Intent), &slot); err != nil {
			return result, err
		}
		n = slot.Node
		e.fd = slot.FD
		e.root = n.Directory
		e.workspace = slot.Workspace
		for _, child := range slot.Children {
			answer := e.request(process.Request{Op: "call", Target: child})
			if answer.Error != "" {
				return process.End{Result: answer}, nil
			}
			results = append(results, answer.Value)
		}
	}
	if d.Mode == "think" {
		n.Executables = append(slices.Clone(n.Executables), conversion.Command)
	}
	e.frame = act.NewFrame(n, results)
	if d.Mode != "act" && d.Mode != "tree" {
		e.frame.Author = d.Mode
	}
	if d.Mode == "think" {
		e.frame.Selection = &act.Selection{LocalInspection: true, OnDemand: true, Suites: conversion.Suites(), Focus: ".", IntentReview: true, Ergonomics: true}
	}
	env := starlark.StringDict{"received_json": starlark.String(encode(act.Received(n, results))), "json": starjson.Module}
	if d.Mode == "tree" {
		if n.Image == "think" {
			e.frame.Author = "think"
		}
		usage := readonly.Usage
		if mutates(n.Executables) {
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
		text, err := normalize(human, raw)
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

func (e *evaluator) observe(x act.Exec) act.Observation {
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
	q, local := e.project(x)
	if local != nil {
		return *local
	}
	q.Level = e.frame.Next
	q.Value = encode(call)
	return observation(q, e.request(q), e.workspace)
}

// project maps a held-path command onto a kernel request at the projection
// boundary. Paths are resolved from the exec's directory and operand
// origins to a path relative to the frame's descriptor. The kernel checks
// that path and the descriptor's rights and records the resolved result.
// A path that leaves the descriptor is passed through so the kernel denies it.
func (e *evaluator) project(x act.Exec) (process.Request, *act.Observation) {
	fail := func(msg string) (process.Request, *act.Observation) {
		return process.Request{}, &act.Observation{Exit: 1, Stderr: msg}
	}
	if len(x.Argv) == 0 {
		return fail("empty command")
	}
	a := x.Argv
	q := process.Request{Op: a[0], FD: e.fd}
	switch name := a[0]; name {
	case "help", "capabilities", "judge":
		q.FD = 0
		return q, nil
	case "tree":
		q.Op = "project.tree"
		return q, nil
	case "conversion":
		if len(a) < 2 {
			return fail("wrong arguments for conversion, see tools.conversion.help()")
		}
		q.Op = "conversion." + a[1]
		return q, nil
	case "pwd":
		if len(a) != 1 {
			return fail("wrong arguments for pwd")
		}
		q.FD = 0
		return q, nil
	case "cd":
		if x.FlagCount != 0 || len(a) > 2 {
			return fail("cd expects at most one path")
		}
		// The kernel joins cd's path with its working directory, which
		// mirrors this frame's.
		target := e.root
		if len(a) == 2 && a[1] == "" {
			return fail("empty path")
		}
		if len(a) == 2 {
			target = e.operand(x, 1)
		}
		rel, err := filepath.Rel(x.Directory, target)
		if err != nil {
			return fail("path outside node")
		}
		q.FD = 0
		q.Path = filepath.ToSlash(rel)
		return q, nil
	}
	if _, ok := commands[a[0]]; !ok {
		return fail("unknown or ungranted operation")
	}
	// Mirror the dialect's operand positions. A malformed call still names
	// the working directory, and the runtime reports the argument error.
	index := -1
	switch args := len(a) - 1 - x.FlagCount; {
	case (a[0] == "ls" || a[0] == "du") && args == 0:
	case a[0] == "grep" && args == 2:
		index = x.FlagCount + 2
	case mutates(a[:1]):
		if len(a) > 1 {
			index = 1
		}
	case args == 1:
		index = x.FlagCount + 1
	}
	target := x.Directory
	if index > 0 && a[index] == "" {
		return fail("empty path")
	}
	if index > 0 {
		target = e.operand(x, index)
	}
	rel, err := filepath.Rel(e.root, target)
	if err != nil {
		return fail("path outside node")
	}
	if rel = filepath.ToSlash(rel); rel == "." {
		rel = ""
	}
	q.Path = rel
	return q, nil
}

// operand is the absolute path a command operand names, using the same
// directory and origin rules as the dialect.
func (e *evaluator) operand(x act.Exec, i int) string {
	p := x.Argv[i]
	if filepath.IsAbs(p) {
		return filepath.Clean(p)
	}
	dir := x.Directory
	if i < len(x.Origins) && x.Origins[i] != "" {
		dir = x.Origins[i]
	}
	return filepath.Join(dir, p)
}

// observation turns a kernel outcome back into the dialect's observation.
// cd and pwd answer with a workspace-relative directory, which the
// projection presents as an absolute path.
func observation(q process.Request, out process.Outcome, workspace string) act.Observation {
	if out.Error != "" {
		return act.Observation{Exit: 1, Stderr: out.Error}
	}
	switch q.Op {
	case "cd":
		return act.Observation{Stdout: filepath.Join(workspace, out.Value)}
	case "pwd":
		return act.Observation{Stdout: filepath.Join(workspace, out.Value) + "\n"}
	}
	var obs act.Observation
	if err := json.Unmarshal([]byte(out.Value), &obs); err != nil {
		return act.Observation{Exit: 1, Stderr: err.Error()}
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
		e.end = act.EvaluateSession(&e.session, e.frame, text, e.observe, &e.notices)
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
