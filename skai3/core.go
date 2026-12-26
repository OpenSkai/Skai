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

// Programs keeps compiled cores by name and source. It never keeps what came out of one.
type Programs struct{ compiled map[string]Program }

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

// task is the line that has a worker run a core on this.
func (o Opened) task(core *Handle) []byte {
	b := fmt.Appendf(nil, `{"core":%s,"input":{"parts":[`, core.text)
	for i, h := range o.parts {
		if i > 0 {
			b = append(b, ',')
		}
		b = fmt.Appendf(b, `{"handle":"%s",%s`, h.Name, h.text[1:])
	}
	value, err := encode(o.x.Value)
	if err != nil {
		panic(err) // it is in a handle
	}
	return fmt.Appendf(b, `],"value":%s}}`+"\n", value)
}

// names are what a core can name: what is in its input, at either level.
func (o Opened) names() map[string]bool {
	known := map[string]bool{}
	for _, h := range o.parts {
		known[h.Name] = true
		for _, name := range h.Parts {
			known[name] = true
		}
	}
	return known
}

// namesIn are the same, of an input that came to a worker.
func namesIn(input object) map[string]bool {
	known := map[string]bool{}
	for _, part := range input["parts"].(list) {
		h := part.(object)
		known[h["handle"].(string)] = true
		parts, _ := names(h["parts"])
		for _, name := range parts {
			known[name] = true
		}
	}
	return known
}

// run gives a core its input. Whatever it does, a handle comes out: the last one, after
// its new parts.
func (p *Programs) run(name, source string, input object) []*Handle {
	key := name + "\n" + source
	program := p.compiled[key]
	if program == nil {
		program = compile(name, source)
		if p.compiled == nil {
			p.compiled = map[string]Program{}
		}
		p.compiled[key] = program
	}
	returned, err := program(toStarlark(input))
	if err != nil {
		return []*Handle{failed(clean(err.Error()))}
	}
	value, notJSON := fromStarlark(returned, 0)
	err = notJSON
	if err == nil {
		var made []*Handle
		if made, err = build(value, namesIn(input)); err == nil {
			var out Output
			out, err = readOutput(made[len(made)-1])
			if err == nil && !out.failed {
				return made
			}
			if err == nil {
				err = errors.New("it neither asks nor is done")
			}
		}
	}
	why := clean(err.Error())
	if notJSON == nil {
		if h, err := newHandle(object{"failed": why, "returned": value}); err == nil {
			return []*Handle{h}
		}
	}
	return []*Handle{handle(object{"failed": why, "returned": clean(returned.String())})}
}

func clean(s string) string { return strings.ToValidUTF8(s, "\uFFFD") }

// compile runs a core's file once. What it defines is frozen, so every later run starts
// from the same thing, and is charged for these steps too.
func compile(name, source string) Program {
	file := newThread(name, 0)
	globals, err := starlark.ExecFileOptions(&syntax.FileOptions{}, file, name+".star", source, nil)
	run, _ := globals["run"].(starlark.Callable)
	if err == nil && run == nil {
		err = errors.New("it does not define run(input)")
	}
	return func(input starlark.Value) (starlark.Value, error) {
		if err != nil {
			return nil, err
		}
		return starlark.Call(newThread(name, file.ExecutionSteps()), run, starlark.Tuple{input}, nil)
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

// fromStarlark makes JSON of a value, if that loses nothing.
func fromStarlark(v starlark.Value, depth int) (any, error) {
	if depth > 2*maxDepth { // what a handle can have is checked when it is made
		return nil, errors.New("it is nested too deep")
	}
	switch v := v.(type) {
	case starlark.NoneType:
		return nil, nil
	case starlark.Bool:
		return bool(v), nil
	case starlark.String:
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
		return fromItems(v, depth)
	case starlark.Tuple:
		return fromItems(v, depth)
	case *starlark.Dict:
		o := object{}
		for _, item := range v.Items() {
			key, ok := item[0].(starlark.String)
			if !ok || !utf8.ValidString(string(key)) {
				return nil, errors.New("a key is not a text")
			}
			value, err := fromStarlark(item[1], depth+1)
			if err != nil {
				return nil, err
			}
			o[string(key)] = value
		}
		return o, nil
	}
	return nil, fmt.Errorf("a %s is not JSON", v.Type())
}

func fromItems(items starlark.Indexable, depth int) (any, error) {
	out := make(list, items.Len())
	for i := range out {
		var err error
		if out[i], err = fromStarlark(items.Index(i), depth+1); err != nil {
			return nil, err
		}
	}
	return out, nil
}
