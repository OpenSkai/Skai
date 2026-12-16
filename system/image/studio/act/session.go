package act

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
	"go.starlark.net/syntax"
)

// Session is a serial Starlark REPL owned by one conversation. A saved
// function or tool alias must always dispatch through the current run.
type Session struct {
	globals  starlark.StringDict
	current  run
	program  int
	literals map[site]string
	turn     *Notifications
}

type site struct {
	file      string
	line, col int32
}

func location(p syntax.Position) site { return site{p.Filename(), p.Line, p.Col} }

type Status struct {
	Turn int    `json:"turn"`
	Seq  int    `json:"seq"`
	Kind string `json:"kind"`
	Text string `json:"text"`
	Ref  string `json:"ref,omitempty"`
}

const MaxNotifications = 20
const MaxNotificationChars = 80

// Notifications belongs to one user turn, including all of its programs.
// The driver assigns timestamps and handles delivery.
type Notifications struct {
	Turn    int
	Emit    func(Status)
	sent    int
	Dropped int
}

func (s *Session) Names() []string {
	names := []string{}
	for k := range s.globals {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

func (s *Session) Run(f *Frame, program string, c Caller, turn *Notifications) *End {
	s.turn = turn
	defer func() { s.turn = nil; s.current = run{} }()
	return runProgram(f, program, c, func(*starlark.Thread, string) {}, s)
}

func (s *Session) eval(opts *syntax.FileOptions, thread *starlark.Thread, source string) error {
	s.program++
	file, err := opts.Parse(fmt.Sprintf("program-%d", s.program), source, 0)
	if err != nil {
		return err
	}
	if s.globals == nil {
		s.globals = starlark.StringDict{}
		s.literals = map[site]string{}
	}
	// Starlark strings lose their origin at runtime. Check the source of the
	// actual call, including calls inside saved functions, before emitting.
	syntax.Walk(file, func(n syntax.Node) bool {
		call, ok := n.(*syntax.CallExpr)
		if !ok {
			return true
		}
		for i, arg := range call.Args {
			if kw, ok := arg.(*syntax.BinaryExpr); ok && kw.Op == syntax.EQ {
				id, ok := kw.X.(*syntax.Ident)
				if !ok || id.Name != "text" {
					continue
				}
				arg = kw.Y
			} else if i != 1 {
				continue
			}
			if lit, ok := arg.(*syntax.Literal); ok && lit.Token == syntax.STRING {
				s.literals[location(call.Lparen)] = lit.Value.(string)
			}
		}
		return true
	})
	bindings := s.current.predeclared()
	bindings["notify"] = starlark.NewBuiltin("notify", s.notify)
	for k, v := range bindings {
		s.globals[k] = v
	}
	err = starlark.ExecREPLChunk(file, thread, s.globals)
	for k := range bindings {
		delete(s.globals, k)
	}
	return err
}

func (s *Session) notify(thread *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kwargs []starlark.Tuple) (starlark.Value, error) {
	n := s.turn
	receipt := func(seq int, reason string) (starlark.Value, error) {
		return starlarkstruct.FromStringDict(starlark.String("notification"), starlark.StringDict{
			"ok":      starlark.Bool(reason == ""),
			"seq":     starlark.MakeInt(seq),
			"dropped": starlark.MakeInt(n.Dropped),
			"reason":  starlark.String(reason),
		}), nil
	}
	var kind, text string
	var ref starlark.Value = starlark.None
	if err := starlark.UnpackArgs(b.Name(), args, kwargs, "kind", &kind, "text", &text, "ref?", &ref); err != nil {
		return receipt(0, "expected kind, text and optional ref")
	}
	switch kind {
	case "reading", "searching", "running", "planning", "waiting", "note":
	default:
		return receipt(0, "unknown notification kind")
	}
	literal, ok := s.literals[location(thread.CallFrame(1).Pos)]
	if !ok || literal != text {
		return receipt(0, "text must be a string literal")
	}
	if !utf8.ValidString(text) || utf8.RuneCountInString(text) > MaxNotificationChars || strings.IndexFunc(text, func(r rune) bool { return unicode.IsControl(r) || r == '\u2028' || r == '\u2029' }) >= 0 {
		return receipt(0, fmt.Sprintf("expected one line of at most %d characters", MaxNotificationChars))
	}
	status := Status{Turn: n.Turn, Kind: kind, Text: text}
	if ref != starlark.None {
		h, ok := ref.(*Handle)
		if !ok {
			return receipt(0, "ref must be a handle")
		}
		var refs []string
		for _, p := range h.parts {
			addr, _, _ := strings.Cut(p.addr, ".")
			addr, _, _ = strings.Cut(addr, "[")
			refs = append(refs, addr)
		}
		status.Ref = strings.Join(refs, "+")
	}
	if n.sent >= MaxNotifications {
		n.Dropped++
		return receipt(0, "turn limit reached")
	}
	if n.Emit == nil {
		return receipt(0, "no status receiver")
	}
	n.sent++
	status.Seq = n.sent
	n.Emit(status)
	return receipt(n.sent, "")
}
