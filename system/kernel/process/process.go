// Package process rebuilds a frame's private evaluator from its transcript.
// A builtin blocks at each unanswered request in its evaluator goroutine.
// No Go stack is durable: a rebuild answers the recorded history first.
package process

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	starjson "go.starlark.net/lib/json"
	sta "go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
	"go.starlark.net/syntax"
	"maps"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/node"
)

type Process struct {
	ID, Root       int
	RuntimeVersion int
	Resources      handles.Table
	Exited         bool
}
type Origin struct {
	Path               string
	Transaction, Level int
}
type Frame struct {
	Generation                             int       `json:",omitempty"`
	Pipeline                               *Pipeline `json:",omitempty"`
	Caps                                   node.Caps
	Reads                                  *Log[Origin] `json:"-"`
	ReadsHash                              string       `json:",omitempty"`
	Notices                                []string     `json:",omitempty"`
	Queued                                 string       `json:",omitempty"`
	ID, PID, Parent                        int
	Node, Input, Intent, Digest, Directory string
	Grants                                 []string
	Descriptors                            handles.Descriptors
	// History is read from the journal's exchanges; state keeps its length
	// and running hash.
	History     *Log[Exchange] `json:"-"`
	HistoryLen  int
	HistoryHash string
	Wait        Request
	WaitingFor  int
	Children    []int
	Results     map[int]Outcome
	Finished    bool
	Result      Outcome
}

// Request is what a frame asks the core for. File operations name a
// descriptor and a path relative to it. Open also carries the requested
// rights, sorted and space separated.
type Request struct {
	Generation                int `json:",omitempty"`
	Level                     int `json:",omitempty"`
	Op, Target, Value, System string
	FD                        int
	Path, Rights              string
	Status                    Status
}
type Outcome struct{ Value, Error string }
type Exchange struct {
	Request Request
	Outcome Outcome
}
type End struct {
	Request *Request
	Result  Outcome
}
type Refusal struct{ Code, Why string }

func (r *Refusal) Error() string { return r.Code + ": " + r.Why }

type Interface interface {
	Declare(string)
	Remember(string) string
	Fresh()
	State() string
	Evaluate(string) (string, error)
}

var _ Interface = (*Session)(nil)

type Session struct {
	generation                   int
	view                         handles.Descriptors
	conduit                      *Conduit
	program, Turn, sent, Dropped int
	globals                      sta.StringDict
	literals                     map[site]string
	held                         []any
	mismatch                     bool
	thread                       *sta.Thread
	end                          *Outcome
	cwd                          string
}

var suspend = errors.New("suspended")

func (s *Session) frame() Frame { return s.conduit.Frame() }

func (s *Session) request(q Request) (Outcome, error) {
	if !utf8.ValidString(q.Value) || !utf8.ValidString(q.Target) || !utf8.ValidString(q.System) || !utf8.ValidString(q.Op) || !utf8.ValidString(q.Path) || !utf8.ValidString(q.Rights) {
		return Outcome{}, errors.New("invalid UTF-8 in request")
	}
	q.Generation = s.generation
	o, err := s.conduit.Ask(q)
	if err != nil {
		// A rebuild that diverges, or a stopped evaluator, unwinds the image.
		s.mismatch = true
		return Outcome{}, err
	}
	if q.Op == "cd" && o.Error == "" {
		s.cwd = o.Value
	}
	return o, nil
}

// Start prepares a live evaluator for the frame's image.
func Start(source, initialDir string, f Frame, steps int) (Evaluator, error) {
	return Live(f, errors.New("interpreter replay mismatch"), func(c *Conduit) (End, error) {
		return runImage(source, initialDir, c, steps)
	}), nil
}

// Resume rebuilds the frame's evaluator, runs it to its next end and stops it.
func Resume(source, initialDir string, f Frame, steps int) (End, error) {
	ev, err := Start(source, initialDir, f, steps)
	if err != nil {
		return End{}, err
	}
	defer ev.Stop()
	return ev.Next(f)
}

func runImage(source, initialDir string, c *Conduit, steps int) (End, error) {
	f := c.Frame()
	t := &sta.Thread{Name: "image", Print: func(*sta.Thread, string) {}}
	t.SetMaxExecutionSteps(uint64(steps))
	// Rebuild the descriptor view at entry, then reveal each derived fd
	// only when the corresponding open returns in the transcript.
	d := maps.Clone(f.Descriptors)
	for _, ex := range c.history {
		if ex.Request.Op == "open" && ex.Outcome.Error == "" {
			id, _ := strconv.Atoi(ex.Outcome.Value)
			delete(d, id)
		}
	}
	s := &Session{view: d, conduit: c, thread: t, cwd: initialDir}
	c.Count(t.ExecutionSteps)
	s.Fresh()
	env := sta.StringDict{"intent": sta.String(f.Intent), "json": starjson.Module}
	for _, name := range strings.Fields("declare remember fresh state evaluate exec open call start spawn send receive join exit cd notify") {
		env[name] = sta.NewBuiltin(name, s.builtin)
	}
	file, err := new(syntax.FileOptions).Parse("image.star", source, 0)
	if err != nil {
		return End{}, err
	}
	s.indexLiterals(file)
	globals, err := sta.ExecFile(t, "image.star", source, env)
	var v sta.Value
	if err == nil {
		if globals["main"] == nil {
			return End{}, errors.New("image has no main")
		}
		v, err = sta.Call(t, globals["main"], sta.Tuple{sta.String(f.Input)}, nil)
	}
	if s.mismatch {
		return End{}, errors.New("interpreter replay mismatch")
	}
	if err != nil {
		return End{Result: Outcome{Error: err.Error()}}, nil
	}
	if v == sta.None {
		return End{}, nil
	}
	value, ok := sta.AsString(v)
	if !ok {
		return End{Result: Outcome{Error: "image must return string or None"}}, nil
	}
	return End{Result: Outcome{Value: value}}, nil
}
func (s *Session) Declare(name string) {
	if s.globals[name] == nil {
		s.globals[name] = sta.None
	}
}
func (s *Session) Fresh() {
	s.globals = sta.StringDict{}
	if s.literals == nil {
		s.literals = map[site]string{}
	}
	s.held = []any{s.frame().Intent}
}
func (s *Session) Remember(v string) string {
	s.Turn++
	s.sent = 0
	s.Dropped = 0
	s.held = append(s.held, v)
	return s.delta(len(s.held)-1, nil)
}
func (s *Session) State() string { return s.delta(len(s.held), nil) }
func (s *Session) delta(from int, end *Outcome) string {
	values := map[int]any{}
	for i := from; i < len(s.held); i++ {
		values[i+1] = s.held[i]
	}
	data, _ := json.Marshal(struct {
		Held      map[int]any
		Directory string
		Names     []string
		Bindings  handles.Descriptors
		Caps      node.Caps
		End       *Outcome
	}{values, s.cwd, s.globals.Keys(), s.view, s.frame().Caps, end})
	return string(data)
}
func (s *Session) Evaluate(src string) (string, error) {
	from := len(s.held)
	s.end = nil
	err := s.eval(&syntax.FileOptions{TopLevelControl: true, GlobalReassign: true}, s.thread, src)
	if s.mismatch {
		return "", suspend
	}
	if err != nil && s.end == nil {
		s.end = &Outcome{Error: err.Error()}
	}
	return s.delta(from, s.end), nil
}

func (s *Session) builtin(t *sta.Thread, b *sta.Builtin, args sta.Tuple, kw []sta.Tuple) (sta.Value, error) {
	name := b.Name()
	unpack := func(p ...any) error { return sta.UnpackArgs(name, args, kw, p...) }
	var val string
	q := Request{Op: name}
	var err error
	switch name {
	case "state", "fresh":
		if err = unpack(); err != nil {
			return nil, err
		}
		if name == "fresh" {
			s.generation++
			s.Fresh()
			return sta.None, nil
		}
		return sta.String(s.State()), nil
	case "declare", "remember", "evaluate":
		if err = unpack("text", &val); err != nil {
			return nil, err
		}
		if name == "declare" {
			s.Declare(val)
			return sta.None, nil
		}
		if name == "remember" {
			return sta.String(s.Remember(val)), nil
		}
		v, e := s.Evaluate(val)
		return sta.String(v), e
	case "exec":
		err = unpack("op", &q.Op, "fd?", &q.FD, "value?", &q.Value, "system?", &q.System, "path?", &q.Path)
		if slices.Contains(strings.Fields("open call start spawn send receive join exit cd notify"), q.Op) {
			return nil, errors.New("reserved operation")
		}
	case "open":
		var rights *sta.List
		if err = unpack("fd", &q.FD, "path", &q.Path, "rights", &rights); err != nil {
			return nil, err
		}
		if q.Rights, err = rightsArg(rights); err != nil {
			return nil, err
		}
		return s.open(q)
	case "call", "start", "spawn", "send":
		err = unpack("target", &q.Target, "value", &q.Value)
	case "receive":
		err = unpack("endpoint", &q.Target)
	case "join":
		err = unpack("handle?", &q.FD)
	case "exit":
		err = unpack("value", &q.Value)
	case "cd":
		err = unpack("path", &q.Path)
	case "notify":
		return s.notify(t, b, args, kw)
	}
	if err != nil {
		return nil, err
	}
	out, err := s.request(q)
	if err != nil {
		return nil, err
	}
	if name == "start" {
		return startResult(out)
	}
	if out.Error != "" {
		return nil, errors.New(out.Error)
	}
	return sta.String(out.Value), nil
}

// Refusal is data so an image can join a busy sibling and retry. A
// malformed success is still a protocol error.
func startResult(out Outcome) (sta.Value, error) {
	if out.Error != "" {
		return starlarkstruct.FromStringDict(sta.String("refusal"), sta.StringDict{"error": sta.String(out.Error)}), nil
	}
	id, err := strconv.Atoi(out.Value)
	if err != nil || id < 1 {
		return nil, errors.New("invalid child handle")
	}
	return sta.MakeInt(id), nil
}

func rightsArg(l *sta.List) (string, error) {
	var names []string
	for v := range l.Elements() {
		name, ok := sta.AsString(v)
		if !ok {
			return "", errors.New("rights must be strings")
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return strings.Join(slices.Compact(names), " "), nil
}

// open asks the core to derive a descriptor. The reply is the new number.
func (s *Session) open(q Request) (sta.Value, error) {
	out, err := s.request(q)
	if err != nil {
		return nil, err
	}
	if out.Error != "" {
		return nil, errors.New(out.Error)
	}
	n, err := strconv.Atoi(out.Value)
	if err != nil {
		return nil, err
	}
	if b, ok := s.frame().Descriptors[n]; ok {
		s.view[n] = b
	}
	return sta.MakeInt(n), nil
}

// derive is open in an evaluated program. A path must derive from a held
// value unless the frame may create.
func (s *Session) derive(_ *sta.Thread, _ *sta.Builtin, args sta.Tuple, kw []sta.Tuple) (sta.Value, error) {
	q := Request{Op: "open"}
	var p sta.Value
	var rights *sta.List
	if err := sta.UnpackArgs("open", args, kw, "fd", &q.FD, "path", &p, "rights", &rights); err != nil {
		return nil, err
	}
	h, err := s.operand("open", p)
	if err != nil {
		return nil, err
	}
	q.Path = text(h.value())
	if q.Rights, err = rightsArg(rights); err != nil {
		return nil, err
	}
	return s.open(q)
}

func handleArg(fn string, i int, v sta.Value) (*Handle, error) {
	h, ok := v.(*Handle)
	if !ok {
		return nil, &Refusal{"literal", fmt.Sprintf("%s argument %d must derive from a handle", fn, i+1)}
	}
	return h, nil
}
func scalar(v sta.Value) (string, error) {
	if a, ok := sta.AsString(v); ok {
		return a, nil
	}
	h, e := handleArg("scalar", 0, v)
	if e != nil {
		return "", e
	}
	return text(h.value()), nil
}
func (s *Session) hold(v any) *Handle { s.held = append(s.held, v); return heldHandle(len(s.held), v) }
func (s *Session) operand(name string, v sta.Value) (*Handle, error) {
	if str, ok := sta.AsString(v); ok && slices.Contains(s.frame().Grants, "create") {
		return s.hold(str), nil
	}
	return handleArg(name, 0, v)
}
func (s *Session) bindings() sta.StringDict {
	env := sta.StringDict{"find": sta.NewBuiltin("find", s.find)}
	for _, name := range strings.Fields("held hold inspect page create done give_up cd") {
		env[name] = sta.NewBuiltin(name, s.local)
	}
	for _, name := range []string{"call", "start", "spawn", "send", "receive", "join"} {
		env[name] = sta.NewBuiltin(name, s.coordinate)
	}
	env["open"] = sta.NewBuiltin("open", s.derive)
	// Bind each descriptor operation the frame's grants could satisfy. The
	// core still checks the rights on the descriptor each call names.
	tools := sta.StringDict{"pwd": sta.NewBuiltin("pwd", s.tool)}
	for _, op := range capabilities.Operations(s.frame().Grants) {
		tools[op] = sta.NewBuiltin(op, s.tool)
	}
	names := strings.Join(tools.Keys(), ", ")
	tools["help"] = sta.NewBuiltin("help", func(*sta.Thread, *sta.Builtin, sta.Tuple, []sta.Tuple) (sta.Value, error) {
		return sta.String(names), nil
	})
	env["tools"] = starlarkstruct.FromStringDict(sta.String("tools"), tools)
	return env
}
func (s *Session) local(_ *sta.Thread, b *sta.Builtin, args sta.Tuple, kw []sta.Tuple) (sta.Value, error) {
	name := b.Name()
	var v sta.Value
	var start int
	count := 20
	if name == "held" {
		var n int
		if err := sta.UnpackArgs(name, args, kw, "level", &n); err != nil {
			return nil, err
		}
		if n < 1 || n > len(s.held) {
			return nil, errors.New("unknown level")
		}
		return heldHandle(n, s.held[n-1]), nil
	}
	if err := sta.UnpackArgs(name, args, kw, "value", &v, "start?", &start, "count?", &count); err != nil {
		return nil, err
	}
	h, err := s.operand(name, v)
	if err != nil {
		return nil, err
	}
	switch name {
	case "inspect":
		return sta.String(text(h.value())), nil
	case "page":
		if start < 0 || start > h.Len() || count < 0 {
			return nil, errors.New("invalid page")
		}
		return h.Slice(start, start+min(count, h.Len()-start), 1), nil
	case "hold":
		return s.hold(h.value()), nil
	case "done", "give_up":
		s.end = &Outcome{Value: text(h.value())}
		if name == "give_up" {
			s.end.Error = "give_up"
		}
		return nil, errors.New("end")
	case "cd":
		o, e := s.request(Request{Op: "cd", Path: text(h.value())})
		if e != nil {
			return nil, e
		}
		if o.Error != "" {
			return nil, errors.New(o.Error)
		}
		return sta.None, nil
	}
	return h, nil
}
func (s *Session) tool(_ *sta.Thread, b *sta.Builtin, args sta.Tuple, kw []sta.Tuple) (sta.Value, error) {
	q := Request{Op: b.Name(), Level: len(s.held) + 1}
	if q.Op == "pwd" {
		if err := sta.UnpackArgs(q.Op, args, kw); err != nil {
			return nil, err
		}
		return s.hold(s.cwd), nil
	}
	var v, p sta.Value
	if err := sta.UnpackArgs(q.Op, args, kw, "fd", &q.FD, "path?", &p, "value?", &v); err != nil {
		return nil, err
	}
	for _, arg := range []struct {
		v   sta.Value
		out *string
	}{{p, &q.Path}, {v, &q.Value}} {
		if arg.v != nil && arg.v != sta.None {
			h, err := s.operand(q.Op, arg.v)
			if err != nil {
				return nil, err
			}
			*arg.out = text(h.value())
		}
	}
	q.Level = len(s.held) + 1
	o, e := s.request(q)
	if e != nil {
		return nil, e
	}
	return s.hold(map[string]any{"stdout": o.Value, "error": o.Error, "origin": s.cwd}), nil
}

// Evaluated programs may request coordination, but cannot pass a raw
// authored string in a derive-only frame or override route permissions.
func (s *Session) coordinate(_ *sta.Thread, b *sta.Builtin, args sta.Tuple, kw []sta.Tuple) (sta.Value, error) {
	q := Request{Op: b.Name()}
	var v sta.Value
	var params []any
	if q.Op == "join" {
		params = append(params, "handle?", &q.FD)
	} else {
		params = append(params, "target", &q.Target)
	}
	if q.Op != "join" && q.Op != "receive" {
		params = append(params, "value", &v)
	}
	if err := sta.UnpackArgs(q.Op, args, kw, params...); err != nil {
		return nil, err
	}
	if v != nil {
		h, err := s.operand(q.Op, v)
		if err != nil {
			return nil, err
		}
		q.Value = text(h.value())
	}
	out, err := s.request(q)
	if err != nil {
		return nil, err
	}
	if q.Op == "start" {
		return startResult(out)
	}
	if out.Error != "" {
		return nil, errors.New(out.Error)
	}
	return s.hold(out.Value), nil
}
