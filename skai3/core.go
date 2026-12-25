package main

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"unicode/utf8"

	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

const maxSteps = 1_000_000

// Programs keeps compiled cores by handle. It never keeps what came out of one.
type Programs struct{ byHandle map[string]Program }

// Program is a core's run(input).
type Program func(input starlark.Value) (starlark.Value, error)

// Opened is what a core is given: x and its parts, whose own parts are only names.
type Opened struct {
	x     *Handle
	parts []*Handle
}

func (l *Log) opened(x *Handle) Opened {
	o := Opened{x: x}
	for _, name := range x.Parts {
		o.parts = append(o.parts, l.handles[name])
	}
	return o
}

func (o Opened) starlark() starlark.Value {
	parts := list{}
	for _, h := range o.parts {
		parts = append(parts, object{"handle": h.Name, "value": h.Value, "parts": texts(h.Parts)})
	}
	return toStarlark(object{"value": o.x.Value, "parts": parts})
}

func (o Opened) names() map[string]bool {
	names := map[string]bool{}
	for _, h := range o.parts {
		names[h.Name] = true
		for _, name := range h.Parts {
			names[name] = true
		}
	}
	return names
}

// run gives a core its input. Whatever it does, a handle comes out: the last one, after
// its new parts.
func (p *Programs) run(core *Handle, input Opened) []*Handle {
	made, stop := p.invoke(core, input)
	if stop != nil {
		return []*Handle{failed(stop.Error())}
	}
	return made
}

func (p *Programs) invoke(core *Handle, input Opened) ([]*Handle, error) {
	program := p.byHandle[core.Name]
	if program == nil {
		program = compile(core.str("core"), core.str("source"))
		if p.byHandle == nil {
			p.byHandle = map[string]Program{}
		}
		p.byHandle[core.Name] = program
	}
	returned, err := program(input.starlark())
	if err != nil {
		if err == errWorkerSteps {
			return nil, err
		}
		if len(err.Error()) > workerFrameLimit {
			return nil, errWorkerLimit
		}
		return []*Handle{failed(clean(err.Error()))}, nil
	}
	remaining := workerFrameLimit
	value, notJSON := fromStarlark(returned, 0, &remaining)
	if notJSON == errWorkerLimit || notJSON == errWorkerDepth {
		return nil, notJSON
	}
	err = notJSON
	if err == nil {
		var made []*Handle
		if made, err = build(value, input.names()); err == nil {
			var out Output
			out, err = readOutput(made[len(made)-1])
			if err == nil && !out.failed {
				return made, nil
			}
			if err == nil {
				err = errors.New("it neither asks nor is done")
			}
		}
	}
	why := clean(err.Error())
	if notJSON == nil {
		if h, err := newHandle(object{"failed": why, "returned": value}); err == nil {
			return []*Handle{h}, nil
		}
	}
	return []*Handle{handle(object{"failed": why, "returned": clean(returned.String())})}, nil
}

func clean(s string) string { return strings.ToValidUTF8(s, "\uFFFD") }

// compile runs a core's file once. What it defines is frozen, so every later run starts
// from the same thing, and is charged for these steps too.
func compile(name, source string) Program {
	file := newThread(name, 0)
	globals, err := starlark.ExecFileOptions(&syntax.FileOptions{}, file, name+".star", source, nil)
	if file.ExecutionSteps() > maxSteps {
		err = errWorkerSteps
	}
	run, _ := globals["run"].(starlark.Callable)
	if err == nil && run == nil {
		err = errors.New("it does not define run(input)")
	}
	return func(input starlark.Value) (starlark.Value, error) {
		if err != nil {
			return nil, err
		}
		thread := newThread(name, file.ExecutionSteps())
		result, err := starlark.Call(thread, run, starlark.Tuple{input}, nil)
		if thread.ExecutionSteps() > maxSteps {
			return nil, errWorkerSteps
		}
		return result, err
	}
}

func newThread(name string, used uint64) *starlark.Thread {
	thread := &starlark.Thread{Name: name, Print: func(*starlark.Thread, string) {}, Steps: used}
	thread.SetMaxExecutionSteps(maxSteps + 1) // it stops on reaching this
	return thread
}

// build makes the handle a core describes, after the new ones among its parts.
func build(v any, known map[string]bool) ([]*Handle, error) {
	o, _ := v.(object)
	parts, ok := o["parts"].(list)
	if !ok || !has(o, "value", "parts") {
		return nil, errors.New(`it is not {"value", "parts"}`)
	}
	var made []*Handle
	var names []string
	for _, part := range parts {
		name, isName := part.(string)
		if isName && !known[name] {
			return nil, fmt.Errorf("a part is not the name of something in its input: %.80q", name)
		}
		if !isName {
			inner, err := build(part, known)
			if err != nil {
				return nil, err
			}
			made = append(made, inner...)
			name = inner[len(inner)-1].Name
		}
		names = append(names, name)
	}
	h, err := newHandle(o["value"], names...)
	return append(made, h), err
}

// toStarlark makes a new value. Whole numbers become integers.
func toStarlark(v any) starlark.Value {
	switch v := v.(type) {
	case bool:
		return starlark.Bool(v)
	case string:
		return starlark.String(v)
	case float64:
		if v != math.Trunc(v) {
			return starlark.Float(v)
		}
		if math.Abs(v) < 1<<62 {
			return starlark.MakeInt64(int64(v))
		}
		i, _ := big.NewFloat(v).Int(nil)
		return starlark.MakeBigInt(i)
	case list:
		items := make([]starlark.Value, len(v))
		for i, item := range v {
			items[i] = toStarlark(item)
		}
		return starlark.NewList(items)
	case object:
		d := starlark.NewDict(len(v))
		for _, key := range keys(v) {
			_ = d.SetKey(starlark.String(key), toStarlark(v[key])) // a new dict takes any text
		}
		return d
	}
	return starlark.None
}

// Count the bytes appendString will use between the quotes. Repeated
// references to one string may expand into many copies on the wire.
func escapedBytes(s string) int {
	n := len(s)
	for i := 0; i < len(s) && n <= workerFrameLimit; i++ {
		switch s[i] {
		case '"', '\\', '\b', '\f', '\n', '\r', '\t':
			n++
		default:
			if s[i] < ' ' {
				n += 5
			}
		}
	}
	return n
}

// fromStarlark makes JSON of a value, if that loses nothing.
// Charge a lower bound while expanding shared Starlark collections.
// The frame writer checks exact encoded bytes, including escaped strings.
func fromStarlark(v starlark.Value, depth int, remaining *int) (any, error) {
	if depth > workerDepth {
		return nil, errWorkerDepth
	}
	*remaining--
	if *remaining < 0 {
		return nil, errWorkerLimit
	}
	switch v := v.(type) {
	case starlark.NoneType:
		return nil, nil
	case starlark.Bool:
		return bool(v), nil
	case starlark.String:
		*remaining -= escapedBytes(string(v))
		if *remaining < 0 {
			return nil, errWorkerLimit
		}
		if !utf8.ValidString(string(v)) {
			return nil, errors.New("a text is not valid Unicode")
		}
		return string(v), nil
	case starlark.Float:
		if f := float64(v); !math.IsInf(f, 0) && !math.IsNaN(f) {
			return f, nil
		}
		return nil, errors.New("a number is not finite")
	case starlark.Int:
		f, accuracy := new(big.Float).SetInt(v.BigInt()).Float64()
		if accuracy != big.Exact {
			return nil, errors.New("a number is not exactly a binary64")
		}
		return f, nil
	case *starlark.List:
		return fromItems(v, depth, remaining)
	case starlark.Tuple:
		return fromItems(v, depth, remaining)
	case *starlark.Dict:
		o := object{}
		for _, item := range v.Items() {
			key, ok := item[0].(starlark.String)
			if !ok || !utf8.ValidString(string(key)) {
				return nil, errors.New("a key is not a text")
			}
			*remaining -= escapedBytes(string(key))
			value, err := fromStarlark(item[1], depth+1, remaining)
			if err != nil {
				return nil, err
			}
			o[string(key)] = value
		}
		return o, nil
	}
	return nil, fmt.Errorf("a %s is not JSON", v.Type())
}

func fromItems(items starlark.Indexable, depth int, remaining *int) (any, error) {
	if items.Len() > *remaining {
		return nil, errWorkerLimit
	}
	out := make(list, items.Len())
	for i := range out {
		var err error
		if out[i], err = fromStarlark(items.Index(i), depth+1, remaining); err != nil {
			return nil, err
		}
	}
	return out, nil
}
