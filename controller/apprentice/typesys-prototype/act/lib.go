package act

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
	"go.starlark.net/syntax"
)

// Version is the library's version, recorded with every run.
const Version = "act-0.6" // 0.2: top-level names may be reassigned, as in Python; 0.3: delegate programs; 0.4: the doc says evidence is one handle; 0.5: while loops; 0.6: the doc names .argv

// Bounds of one program (docs/proposals/agentic-programs.md, Bounds).
const (
	MaxHeldBytes = 8 << 20
	MaxCalls     = 32
	MaxSteps     = 1_000_000
	MaxText      = 8 << 10
)

// A Frame is what the driver passes in: its kind, the vars it holds, by
// level, the next free level, and the node's tools, each by the address of
// its name. An act frame's program calls exactly Tools; a delegate frame's
// program calls no tool, and only delegates.
type Frame struct {
	Selection *Selection `json:"-"`
	// Author comes only from the trusted image. Empty means derive-only.
	Author   string         `json:"-"`
	Authored map[int]string `json:",omitempty"`

	// Returned holds the answer handles rendered by done, or its evidence if unpaired.
	Returned []string `json:"-"`

	Flags            map[string]map[string]string `json:",omitempty"`
	WorkingDirectory string                       `json:",omitempty"` // Nonempty only in nodes supporting cd.

	Kind  string // "act" (the default) or "delegate"
	Held  map[int]any
	Next  int
	Tools map[string]string // tool name -> address of its name, e.g. "ls" -> "$1[2].name"
}

func (f *Frame) delegates() bool { return f.Kind == "delegate" }

// A Caller is the driver: it checks each step a program writes, and runs
// an act's argv. The library holds no authority of its own.
type Caller interface {
	// Act checks step, which ends in final: act:, and runs argv. It returns
	// what arrived, or a refusal.
	Act(step string, argv []string) (arrival map[string]any, err error)
	// Delegate checks step, which ends in final: delegate:, runs the child
	// to its end, and returns the child's return, or a refusal.
	Delegate(step string) (arrival map[string]any, err error)
}

// A Refusal is the driver's or the library's refusal of a program, by code.
type Refusal struct{ Code, Why string }

func (r *Refusal) Error() string { return r.Code + ": " + r.Why }

// An End is how a program ended: "done" or "give-up" with the final step,
// "continue" when it fell off the end, or "refused" with the refusal and
// the program's line. Steps are the act steps it ran, in order.
type End struct {
	Kind    string
	Final   string
	Refusal *Refusal
	Line    int
	Steps   []string
	Calls   int
}

type run struct {
	f      *Frame
	caller Caller
	steps  []string
	calls  int
	end    *End
}

// finished stops the program at a final.
var finished = errors.New("finished")

// step writes one step: a substitution line for each part, once per step,
// then the final over the groups, each group a $n or a join $a+$b.
func (r *run) step(final string, groups [][]part) string {
	var lines []string
	level := map[string]int{}
	names := make([]string, len(groups))
	for i, g := range groups {
		ns := make([]string, len(g))
		for j, p := range g {
			n, ok := level[p.key()]
			if !ok {
				n = r.f.Next
				r.f.Next++
				level[p.key()] = n
				lines = append(lines, p.line(n))
			}
			ns[j] = fmt.Sprintf("$%d", n)
		}
		names[i] = strings.Join(ns, "+")
	}
	return strings.Join(append(lines, strings.TrimSpace(final+" "+strings.Join(names, " "))), "\n")
}

func (r *run) argument(fn string, i int, v starlark.Value) (*Handle, error) {
	if r.f.Author != "" {
		if value, ok := starlark.AsString(v); ok {
			s := r.f.Selection
			intern := s != nil && s.Ergonomics && fn != "create"
			if intern {
				if n, ok := s.operands[value]; ok {
					return heldHandle(n, value), nil
				}
				if s.operands == nil {
					s.operands = make(map[string]int)
				}
				s.operands[value] = r.f.Next
			}
			if r.f.Authored == nil {
				r.f.Authored = map[int]string{}
			}
			n := r.f.Next
			r.f.Next++
			r.f.Held[n] = value
			r.f.Authored[n] = r.f.Author
			return heldHandle(n, value), nil
		}
	}
	return handleArg(fn, i, v)
}

func handleArg(fn string, i int, v starlark.Value) (*Handle, error) {
	h, ok := v.(*Handle)
	if !ok {
		return nil, &Refusal{"literal", fmt.Sprintf("%s: argument %d is a %s, not a handle: derive it from what the frame holds", fn, i+1, v.Type())}
	}
	return h, nil
}

// Node drivers receive origins beside argv. Legacy step drivers still
// receive their original argument list. A join starts at its leftmost part.
type originCaller interface {
	ActWithOrigins(step string, argv, origins []string, flagCount int) (map[string]any, error)
}

func (r *run) call(step string, argv []string, arguments [][]part) (map[string]any, error) {
	if c, ok := r.caller.(originCaller); ok {
		var origins []string
		flagCount := 0
		for i, parts := range arguments {
			if owner := parts[0].flagOwner; owner != "" {
				if owner != argv[0] || i != flagCount {
					return nil, &Refusal{"flag", fmt.Sprintf("%s: flags must belong to this executable and precede operands", argv[0])}
				}
				flagCount++
			}
			if base := parts[0].origin; base != "" {
				if origins == nil {
					origins = make([]string, len(argv))
				}
				origins[i+1] = base
			}
		}
		return c.ActWithOrigins(step, argv, origins, flagCount)
	}
	return r.caller.Act(step, argv)
}

func (r *run) tool(name, addr string) *starlark.Builtin {
	return starlark.NewBuiltin(name, func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		if len(kwargs) > 0 {
			return nil, &Refusal{"literal", name + ": keyword arguments are not a tool's arguments"}
		}
		if r.calls >= MaxCalls {
			return nil, &Refusal{"calls", fmt.Sprintf("a program makes at most %d calls", MaxCalls)}
		}
		groups := [][]part{{{addr: addr, v: name}}}
		argv := []string{name}
		for i, a := range args {
			h, err := r.argument(name, i, a)
			if err != nil {
				return nil, err
			}
			groups = append(groups, h.parts)
			argv = append(argv, text(h.value()))
		}
		s := r.step("final: act:", groups)
		arrival, err := r.call(s, argv, groups[1:])
		if err != nil {
			return nil, err
		}
		return r.arrive(s, arrival), nil
	})
}

// cd uses the same pause/observe boundary as tool calls. No process changes
// directory. The node driver validates the target before updating the frame.
func (r *run) cd(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	if r.calls >= MaxCalls {
		return nil, &Refusal{"calls", "program call limit reached"}
	}
	var path starlark.Value
	if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 0, &path); err != nil {
		return nil, err
	}
	argv := []string{"cd"}
	var arguments [][]part
	step := "final: cd"
	if path != nil {
		if path == starlark.String("..") {
			step += " .."
			argv = append(argv, "..")
		} else {
			h, err := r.argument("cd", 0, path)
			if err != nil {
				return nil, err
			}
			arguments = [][]part{h.parts}
			step = r.step("final: cd", arguments)
			argv = append(argv, text(h.value()))
		}
	}
	arrival, err := r.call(step, argv, arguments)
	if err != nil {
		return nil, err
	}
	result := r.arrive(step, arrival)
	if arrival["exit"] != 0 {
		return nil, &Refusal{"directory", text(arrival["stderr"])}
	}
	return result, nil
}

// arrive records a call that ran, and holds what arrived at the next level.
func (r *run) arrive(s string, arrival map[string]any) *Handle {
	r.calls++
	r.steps = append(r.steps, s)
	n := r.f.Next
	r.f.Held[n] = arrival
	r.f.Next++
	return heldHandle(n, arrival)
}

// handles are the members of a list or tuple, each a handle.
func handles(fn, what string, v starlark.Value) ([]*Handle, error) {
	var seq starlark.Indexable
	switch x := v.(type) {
	case *starlark.List:
		seq = x
	case starlark.Tuple:
		seq = x
	default:
		return nil, &Refusal{"literal", fmt.Sprintf("%s: %s is a %s, not a list of handles", fn, what, v.Type())}
	}
	out := make([]*Handle, seq.Len())
	for i := range out {
		h, ok := seq.Index(i).(*Handle)
		if !ok {
			return nil, &Refusal{"literal", fmt.Sprintf("%s: %s[%d] is a %s, not a handle: derive it from what the frame holds", fn, what, i, seq.Index(i).Type())}
		}
		out[i] = h
	}
	return out, nil
}

// delegate opens a child frame and waits for it: the step it stands for is
// a delegation of the goal, the details, then the tools, and what arrives is
// the child's return. Which tools a child may hold is the driver's check.
func (r *run) delegate() *starlark.Builtin {
	return starlark.NewBuiltin("delegate", func(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
		var goal, tools starlark.Value
		var details starlark.Value = starlark.NewList(nil)
		if err := starlark.UnpackArgs(b.Name(), args, kwargs, "goal", &goal, "tools", &tools, "details?", &details); err != nil {
			return nil, err
		}
		if r.calls >= MaxCalls {
			return nil, &Refusal{"calls", fmt.Sprintf("a program makes at most %d calls", MaxCalls)}
		}
		g, err := handleArg("delegate", 0, goal)
		if err != nil {
			return nil, err
		}
		ds, err := handles("delegate", "details", details)
		if err != nil {
			return nil, err
		}
		ts, err := handles("delegate", "tools", tools)
		if err != nil {
			return nil, err
		}
		groups := [][]part{g.parts}
		for _, h := range append(ds, ts...) {
			groups = append(groups, h.parts)
		}
		s := r.step("final: delegate:", groups)
		arrival, err := r.caller.Delegate(s)
		if err != nil {
			return nil, err
		}
		return r.arrive(s, arrival), nil
	})
}

// Predeclared is everything a program can name. It is built per run from
// the frame: handles on its vars, its tools and nothing else in an act
// frame, delegate and no tool in a delegate frame, the finals. There is no
// load(), so a program reaches nothing more.
func (r *run) predeclared() starlark.StringDict {
	d := r.names()
	if r.f.Author != "" {
		d["create"] = starlark.NewBuiltin("create", func(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
			var value starlark.Value
			if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 1, &value); err != nil {
				return nil, err
			}
			return r.argument("create", 0, value)
		})
	}
	if r.f.delegates() {
		d["delegate"] = r.delegate()
		return d
	}
	if r.f.WorkingDirectory != "" {
		d["cd"] = starlark.NewBuiltin("cd", r.cd)
	}
	tools := starlark.StringDict{}
	for name, addr := range r.f.Tools {
		b := r.tool(name, addr)
		if flags, ok := r.f.Flags[name]; ok {
			tools[name] = bindFlags(b, flags)
		} else {
			tools[name] = b
		}
	}
	if r.f.Selection != nil {
		if r.f.Selection.Ergonomics {
			d["find"] = starlark.NewBuiltin("find", r.find)
			d["runtime"] = &runtimeInfo{r}
		}
		d["hold"] = starlark.NewBuiltin("hold", r.selectValue)
		d["inspect"] = starlark.NewBuiltin("inspect", r.selectValue)
		d["focus"] = starlark.NewBuiltin("focus", r.focus)
		d["judge"] = starlark.NewBuiltin("judge", r.selectionEffect)
		if tools["ls"] != nil && tools["cat"] != nil {
			if r.f.Selection.IntentReview {
				d["propose_intent"] = starlark.NewBuiltin("propose_intent", r.proposeIntent)
			}
			tools["tree"] = starlark.NewBuiltin("tree", r.selectionEffect)
		}
	}
	if r.f.Selection == nil || r.f.Selection.Suites != nil {
		r.bindDiscovery(tools)
	}
	d["tools"] = &starlarkstruct.Module{Name: "tools", Members: tools}
	return d
}

// names are what a program of either kind can name.
func (r *run) names() starlark.StringDict {
	held := func(n int) (*Handle, error) {
		v, ok := r.f.Held[n]
		if !ok {
			return nil, fmt.Errorf("$%d is not a var this frame holds", n)
		}
		return heldHandle(n, v), nil
	}
	received, _ := held(1)
	return starlark.StringDict{
		"received": received,
		"held": starlark.NewBuiltin("held", func(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
			var n int
			if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 1, &n); err != nil {
				return nil, err
			}
			return held(n)
		}),
		"words": starlark.NewBuiltin("words", func(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
			var v starlark.Value
			var w string
			if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 2, &v, &w); err != nil {
				return nil, err
			}
			h, err := r.argument("words", 0, v)
			if err != nil {
				return nil, err
			}
			p, err := h.whole()
			if err != nil {
				return nil, err
			}
			if !wordsIn(text(p.v), w) {
				return starlark.None, nil
			}
			return &Handle{[]part{{addr: p.addr, words: &w, v: w, origin: p.origin}}}, nil
		}),
		"done": starlark.NewBuiltin("done", func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
			if len(kwargs) > 0 || len(args)%2 != 1 {
				return nil, &Refusal{"item", "done(evidence, goal_part, answer, ...): the evidence, then pairs"}
			}
			var groups [][]part
			for i, a := range args {
				h, err := r.argument("done", i, a)
				if err != nil {
					return nil, err
				}
				groups = append(groups, h.parts)
			}
			for i, parts := range groups {
				if len(groups) == 1 || (i >= 2 && i%2 == 0) {
					r.f.Returned = append(r.f.Returned, text((&Handle{parts}).value()))
				}
			}
			r.end = &End{Kind: "done", Final: r.step("final: return: done", groups)}
			return nil, finished
		}),
		"give_up": starlark.NewBuiltin("give_up", func(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
			if err := starlark.UnpackPositionalArgs(b.Name(), args, kwargs, 0); err != nil {
				return nil, err
			}
			r.end = &End{Kind: "give-up", Final: "final: give-up"}
			return nil, finished
		}),
	}
}

var atLine = regexp.MustCompile(`program(?:-\d+)?:(\d+):`)

// Run runs one program against f, calling c for each act. f.Held and
// f.Next are updated with what arrived.
func Run(f *Frame, program string, c Caller) *End {
	return runProgram(f, program, c, nil, nil)
}

// RunSilent runs a program without letting Starlark print to process stderr.
func RunSilent(f *Frame, program string, c Caller) *End {
	return runProgram(f, program, c, func(*starlark.Thread, string) {}, nil)
}

func runProgram(f *Frame, program string, c Caller, printFn func(*starlark.Thread, string), session *Session) *End {
	f.Returned = nil
	if f.Selection != nil {
		f.Selection.begin()
	}
	r := &run{f: f, caller: c}
	if session != nil {
		session.current = *r
		r = &session.current
	}
	end := func(e *End) *End {
		e.Steps, e.Calls = r.steps, r.calls
		return e
	}
	if len(program) > MaxText {
		return end(&End{Kind: "refused", Refusal: &Refusal{"starlark", fmt.Sprintf("a program is at most %d bytes", MaxText)}})
	}
	thread := &starlark.Thread{Name: "act", Print: printFn} // no Load: a program names only what predeclared gives it
	thread.SetMaxExecutionSteps(MaxSteps)
	opts := &syntax.FileOptions{TopLevelControl: true, GlobalReassign: true, While: true}
	var err error
	if session != nil {
		err = session.eval(opts, thread, program)
	} else {
		_, err = starlark.ExecFileOptions(opts, thread, "program", program, r.predeclared())
	}
	if err == nil {
		return end(&End{Kind: "continue"})
	}
	if errors.Is(err, finished) {
		return end(r.end)
	}
	e := &End{Kind: "refused"}
	var ref *Refusal
	var ee *starlark.EvalError
	switch {
	case errors.As(err, &ref):
		e.Refusal = ref
	case strings.Contains(err.Error(), "too many steps"):
		e.Refusal = &Refusal{"steps", fmt.Sprintf("a program runs at most %d steps", MaxSteps)}
	case strings.Contains(err.Error(), "literal: "):
		e.Refusal = &Refusal{"literal", strings.SplitN(err.Error(), "literal: ", 2)[1]}
	default:
		e.Refusal = &Refusal{"starlark", err.Error()}
	}
	if errors.As(err, &ee) && len(ee.CallStack) > 0 {
		e.Line = int(ee.CallStack[0].Pos.Line)
	} else if m := atLine.FindStringSubmatch(err.Error()); m != nil {
		e.Line, _ = strconv.Atoi(m[1]) // a syntax or resolve error, before the program ran
	}
	return end(e)
}

// Doc is the library section of the prompt, generated from what this frame
// binds, so the prompt names exactly the tools the program can call.
func Doc(f *Frame) string {
	names := make([]string, 0, len(f.Tools))
	for n := range f.Tools {
		names = append(names, n)
	}
	sort.Strings(names)
	var b strings.Builder
	fmt.Fprintf(&b, "Library %s. A program is Starlark (a Python dialect). It sees only these names:\n", Version)
	b.WriteString(`  received            a handle on var $1
  held(n)             a handle on var $n
  h.field, h[i], h[i:j], h.lines()
                      parts of a handle, as handles; indexes from 0
  h.text, len(h)      plain values: use them in conditions, never as arguments
  words(h, "w")       the words w as a handle, if they are a run of words in h; else None
  a + b               two handles joined with '/', as $a+$b
  done(e, g, a, ...)  the goal is done: e, what shows it, one handle and never a join;
                      then pairs, a part of the goal and its answer
  give_up()           what this frame holds cannot reach the goal
`)
	if f.WorkingDirectory != "" && !f.delegates() {
		b.WriteString("  Results record .cwd at call time and .origin for relative paths. Listing names stay relative to the listed directory after cd. Joined paths use the left handle’s origin. User text uses the current directory.\n")
		b.WriteString("  cd(h)               enter a directory by path handle, e.g. cd(tools.ls().stdout.lines()[0]) if the first entry is a directory. The granted root is fixed. Relative paths use the current directory. cd(\"..\") moves up. cd() resets to the granted root. Failure stops the program and preserves the previous directory.\n")
	}
	if f.delegates() {
		b.WriteString(`  delegate(g, [t, ...], details=[h, ...])
                      open a child frame with goal g, a part of what this frame holds, and
                      tools t, handles on tools this frame received, fewer than it holds;
                      wait for its return, and return a handle on it
                      (.status, .evidence, .answers[i].goal, .answers[i].value)
This frame delegates: its program calls no tool.
`)
	}
	if len(f.Flags) > 0 {
		b.WriteString("  Pass flag handles first, then operands. Flags belong to one executable. Never pass a string as a flag.\n")
	}
	for _, n := range names {
		fmt.Fprintf(&b, "  tools.%s(h, ...)%s run %s; returns a handle on what arrived (.exit, .stdout, .stderr, and .argv, the call)\n",
			n, strings.Repeat(" ", max(1, 9-len(n))), n)
		flagDocs(&b, n, f.Flags[n])
	}
	b.WriteString("Every argument and answer must be a handle. A program that ends without done or give_up hands the next step back to you.\n")
	doc := b.String()
	if f.Author != "" {
		doc = strings.Replace(doc, "plain values: use them in conditions, never as arguments", "plain values for local computation", 1)
		doc = strings.Replace(doc, "Every argument and answer must be a handle.", "create(text) holds authored text and returns a reusable handle. Tool operands, cd, words and done also hold strings automatically. Existing handles retain their source.", 1)
	}
	return doc
}
