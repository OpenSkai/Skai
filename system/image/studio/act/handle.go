// Package act runs an act program: a step written in Starlark against the
// skyra library (docs/proposals/agentic-programs.md, the act kind). A program sees only what
// Predeclared gives it: handles on what the frame holds, the frame's own
// tools, and the finals. Every value it can pass to a tool or a return is a
// handle, a part of what was received or arrived; a run is recorded as the
// steps it stands for, in the substitution syntax of experiments 67-72.
package act

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

// A part is one substitution: an address into a held var, and the words
// matched in it, if any. Its value is what the address holds.
type part struct {
	hit       *searchHit
	flagOwner string // only an executable-supplied flag can set this
	origin    string // directory for relative paths, empty for non-tool inputs
	addr      string
	words     *string
	v         any
}

// Reconstruct the same origin for a fresh arrival and a later held(n).
func heldHandle(n int, v any) *Handle {
	var origin string
	if record, ok := v.(map[string]any); ok && n != 1 {
		origin, _ = record["origin"].(string)
	}
	return &Handle{[]part{{addr: fmt.Sprintf("$%d", n), v: v, origin: origin}}}
}

// line is the part's substitution line, at level n.
func (p part) line(n int) string {
	if p.words != nil {
		return fmt.Sprintf("$%d := %s / %q", n, p.addr, *p.words)
	}
	return fmt.Sprintf("$%d := %s", n, p.addr)
}

func (p part) key() string {
	if p.words != nil {
		return p.addr + " / " + *p.words
	}
	return p.addr
}

// A Handle is a part of what the frame holds, or two or more parts joined
// with '/', as a step's $a+$b joins them. Only the library makes handles.
type Handle struct {
	parts []part
}

var (
	_ starlark.HasAttrs  = (*Handle)(nil)
	_ starlark.Sliceable = (*Handle)(nil)
	_ starlark.Iterable  = (*Handle)(nil)
	_ starlark.HasBinary = (*Handle)(nil)
)

func (h *Handle) whole() (part, error) {
	if len(h.parts) != 1 {
		return part{}, fmt.Errorf("literal: %s is a join, a path; take parts before joining", h)
	}
	if h.parts[0].words != nil {
		return part{}, fmt.Errorf("literal: %s is matched words; take parts of what they were matched in", h)
	}
	return h.parts[0], nil
}

func (h *Handle) String() string {
	keys := make([]string, len(h.parts))
	for i, p := range h.parts {
		keys[i] = p.key()
	}
	return "handle(" + strings.Join(keys, " + ") + ")"
}
func (h *Handle) Type() string          { return "handle" }
func (h *Handle) Freeze()               {}
func (h *Handle) Truth() starlark.Bool  { return text(h.value()) != "" }
func (h *Handle) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable: handle") }

// value is what the handle holds; a join's value is its parts' text joined
// with '/', as the experiments' drivers join an act's argument.
func (h *Handle) value() any {
	if len(h.parts) == 1 {
		return h.parts[0].v
	}
	s := make([]string, len(h.parts))
	for i, p := range h.parts {
		if i == 0 {
			s[i] = strings.TrimRight(text(p.v), "/")
		} else {
			s[i] = strings.Trim(text(p.v), "/")
		}
	}
	return strings.Join(s, "/")
}

// Attr reads a record's field as a handle, and .text as a plain string:
// plain values steer the program, and cannot leave it.
func (h *Handle) Attr(name string) (starlark.Value, error) {
	if name == "text" {
		return starlark.String(text(h.value())), nil
	}
	if name == "lines" {
		return starlark.NewBuiltin("lines", func(*starlark.Thread, *starlark.Builtin, starlark.Tuple, []starlark.Tuple) (starlark.Value, error) {
			p, err := h.whole()
			if err != nil {
				return nil, err
			}
			n := h.Len()
			out := make([]starlark.Value, n)
			for i := range n {
				out[i] = item(p, i, i+1)
			}
			return starlark.NewList(out), nil
		}), nil
	}
	p, err := h.whole()
	if err != nil {
		return nil, err
	}
	if p.hit != nil {
		switch name {
		case "match":
			return p.hit.match, nil
		case "context":
			return p.hit.context, nil
		}
	}
	m, ok := p.v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s has no field .%s: it is not a record", h, name)
	}
	v, ok := m[name]
	if !ok {
		return nil, fmt.Errorf("%s has no field .%s", h, name)
	}
	return &Handle{[]part{{addr: p.addr + "." + name, v: v, origin: p.origin}}}, nil
}

func (h *Handle) AttrNames() []string {
	names := []string{"lines", "text"}
	if len(h.parts) == 1 && h.parts[0].words == nil {
		if h.parts[0].hit != nil {
			names = append(names, "context")
		}
		if m, ok := h.parts[0].v.(map[string]any); ok {
			for k := range m {
				names = append(names, k)
			}
		}
	}
	sort.Strings(names)
	return names
}

// items are a value's items: a series' members, or a text's lines, as the
// drivers' addresses read them ($k[i] is item or line i, from 1).
func items(v any) []any {
	if l, ok := v.([]any); ok {
		return l
	}
	s := strings.Split(text(v), "\n")
	if len(s) > 0 && s[len(s)-1] == "" {
		s = s[:len(s)-1]
	}
	out := make([]any, len(s))
	for i, x := range s {
		out[i] = x
	}
	return out
}

// item is items i..j-1 of p, zero-based, at the one-based address the step
// syntax writes: one item is $k[i+1], a run is $k[i+1:j].
func item(p part, i, j int) *Handle {
	all := items(p.v)
	if j == i+1 {
		return &Handle{[]part{{addr: fmt.Sprintf("%s[%d]", p.addr, i+1), v: all[i], origin: p.origin}}}
	}
	run := all[i:j]
	var v any = run
	if _, list := p.v.([]any); !list {
		s := make([]string, len(run))
		for k, x := range run {
			s[k] = x.(string)
		}
		v = strings.Join(s, "\n")
	}
	return &Handle{[]part{{addr: fmt.Sprintf("%s[%d:%d]", p.addr, i+1, j), v: v, origin: p.origin}}}
}

func (h *Handle) Len() int {
	p, err := h.whole()
	if err != nil {
		return 0
	}
	return len(items(p.v))
}

func (h *Handle) Index(i int) starlark.Value {
	p, _ := h.whole()
	return item(p, i, i+1)
}

func (h *Handle) Slice(start, end, step int) starlark.Value {
	p, _ := h.whole()
	if step != 1 || start >= end {
		return starlark.None // an address names a run, in order: no stride, no empty run
	}
	return item(p, start, end)
}

func (h *Handle) Iterate() starlark.Iterator {
	n := h.Len()
	return &handleIter{h: h, n: n}
}

type handleIter struct {
	h    *Handle
	i, n int
}

func (it *handleIter) Next(p *starlark.Value) bool {
	if it.i >= it.n {
		return false
	}
	*p = it.h.Index(it.i)
	it.i++
	return true
}
func (it *handleIter) Done() {}

// Binary joins two handles with '/', as $a+$b does. Anything else on either
// side is a literal, and is refused.
func (h *Handle) Binary(op syntax.Token, y starlark.Value, side starlark.Side) (starlark.Value, error) {
	if op != syntax.PLUS {
		return nil, nil
	}
	o, ok := y.(*Handle)
	if !ok {
		return nil, fmt.Errorf("literal: %s cannot be joined to a handle; derive it from what the frame holds", y.Type())
	}
	if h.parts[0].flagOwner != "" || o.parts[0].flagOwner != "" {
		return nil, &Refusal{"flag", "a flag cannot be joined to a path"}
	}
	if side == starlark.Left {
		return &Handle{append(append([]part{}, h.parts...), o.parts...)}, nil
	}
	return &Handle{append(append([]part{}, o.parts...), h.parts...)}, nil
}

// text is a value as text, as the drivers render one.
func text(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case []any:
		s := make([]string, len(x))
		for i, y := range x {
			s[i] = text(y)
		}
		return strings.Join(s, "\n")
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		s := make([]string, len(keys))
		for i, k := range keys {
			s[i] = k + ": " + text(x[k])
		}
		return strings.Join(s, "\n")
	case json.Number:
		return x.String()
	default:
		return fmt.Sprint(x)
	}
}

// wordsIn is the drivers' match: w as a run of words in s.
func wordsIn(s, w string) bool {
	return regexp.MustCompile(`(^|[^A-Za-z0-9])` + regexp.QuoteMeta(w) + `($|[^A-Za-z0-9])`).MatchString(s)
}
