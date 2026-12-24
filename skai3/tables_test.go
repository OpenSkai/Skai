package main

import (
	"fmt"
	"math"
	"math/rand"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// body makes a core that does this with its input.
func body(lines string) string {
	return "def new(v, p = []): return {\"value\": v, \"parts\": p}\ndef run(input):\n    memory, f, x, z = input[\"parts\"]\n    " +
		strings.ReplaceAll(strings.TrimSpace(lines), "\n", "\n    ") + "\n"
}

// What a core returns, and what is made of it.
func TestS11CoreOutputs(t *testing.T) {
	const ok, nothing = "ok", "nothing"
	for name, row := range map[string]struct{ source, want string }{
		// Situation 11.
		"throws":       {body(`fail("boom")`), "boom"},
		"loops":        {body("for i in range(10000000): pass"), "too many steps"},
		"wrong-index":  {body(`return new({"done": 1, "put": {"a": 1}}, [new(1)])`), "neither an index"},
		"minus-index":  {body(`return new({"done": 1, "put": {"a": -1}}, [new(1)])`), "neither an index"},
		"syntax":       {"def run(", "end of file"},
		"no-run":       {"x = 1", "does not define run"},
		"loads":        {"load('a.star', 'b')\ndef run(input): pass", "load"},
		"clock":        {body("return time.now()"), "undefined: time"},
		"top-loops":    {"x = [i for i in range(400000)]\ndef run(input):\n    for i in range(400000): pass", "too many steps"},
		"none":         {body("pass"), "is not"},
		"empty":        {body("return new({})"), "neither asks nor"},
		"both":         {body(`return new({"ask": "read", "done": 1}, [new(1), new(1)])`), "neither asks nor"},
		"extra":        {body(`return new({"done": 1, "also": 1})`), "neither asks nor"},
		"forged-fail":  {body(`return new({"failed": "x"})`), "neither asks nor"},
		"no-parts":     {body(`return {"value": {"done": 1}}`), "is not"},
		"ask-one-part": {body(`return new({"ask": "read"}, [new(1)])`), "an ask needs"},
		"ask-number":   {body(`return new({"ask": 1}, [new(1), new(1)])`), "an ask needs"},
		"unknown-part": {body(`return new({"done": 1}, ["h/00"])`), "not the name of something in its input"},
		"part-number":  {body(`return new({"done": 1}, [7])`), "is not"},
		"put-none":     {body(`return new({"done": 1, "put": None})`), "put is not an object"},
		"put-true":     {body(`return new({"done": 1, "put": {"a": True}}, [new(1)])`), "neither an index"},
		"put-half":     {body(`return new({"done": 1, "put": {"a": 0.5}}, [new(1)])`), "neither an index"},
		"put-act-text": {body(`return new({"done": 1, "put": {"a": [0, "1"]}}, [new(1)])`), "neither an index"},
		"put-three":    {body(`return new({"done": 1, "put": {"a": [0, 1, 2]}}, [new(1)])`), "neither an index"},
		"big-number":   {body(`return new({"done": 9007199254740993})`), "binary64"},
		"infinite":     {body(`return new({"done": float("inf")})`), "finite"},
		"bad-text":     {body(`return new({"done": "\xff"})`), "non-ASCII hex escape"},
		"half-text":    {body(`return new({"done": "é"[:1]})`), "Unicode"},
		"number-key":   {body(`return new({"done": {1: 2}})`), "a key is not a text"},
		"function":     {body(`return run`), "not JSON"},
		"too-deep":     {body("l = []\nfor i in range(2000): l = [l]\nreturn new({\"done\": l})"), "deep"},
		"itself":       {body("l = []\nl.append(l)\nreturn new({\"done\": l})"), "deep"},
		"while":        {body("while True: pass"), "while"},
		"recursion":    {body("return run(input)"), "recursively"},
		// What put refuses.
		"name-empty":  {body(`return new({"done": 1, "put": {"": 0}}, [new(1)])`), "name of a new place"},
		"name-long":   {body(`return new({"done": 1, "put": {"é" * 101: 0}}, [new(1)])`), "name of a new place"},
		"name-hash":   {body(`return new({"done": 1, "put": {"#1": 0}}, [new(1)])`), "name of a new place"},
		"name-mixed":  {body(`return new({"done": 1, "put": {"#*": 0}}, [new(1)])`), "name of a new place"},
		"act-minus":   {body(`return new({"done": 1, "put": {"a": [0, -1]}}, [new(1)])`), "act -1"},
		"act-later":   {body(`return new({"done": 1, "put": {"a": [0, 1000000]}}, [new(1)])`), "act 1000000"},
		"ask-forever": {body(`return new({"ask": "x"}, [new(1), new(1)])`), "more than 100"},
		// What is fine.
		"name-100":     {body(`return new({"done": 1, "put": {"é" * 100: 0}}, [new(1)])`), ok},
		"name-star":    {body(`return new({"done": 1, "put": {"a*b*": 0}}, [new(1)])`), ok},
		"put-float":    {body(`return new({"done": 1.0, "put": {"a": 0.0}}, (new(1),))`), ok},
		"put-earlier":  {body(`return new({"done": 1, "put": {"a": (0, 0), "b": [None, 1]}}, [new(1)])`), ok},
		"put-empty":    {body(`return new({"done": 1, "put": {"a": None}})`), ok},
		"put-repeated": {body(`return new({"done": 1, "put": {"a": 0, "b": 1}}, [new(1), new(1)])`), ok},
		"parts-inside": {body(`return new({"done": 1, "put": {"a": 0}}, [new(1, [new(2), z["handle"], x["parts"][0] if x["parts"] else new(3)])])`), ok},
		"puts-frame":   {body(`return new({"done": 1, "put": {"a": 0}}, [x["handle"]])`), ok},
		"no-put":       {body(`return new({"done": 1})`), nothing},
		"put-nothing":  {body(`return new({"done": 1, "put": {}})`), nothing},
		"prints":       {body("print(\"hello\")\nreturn new({\"done\": 1})"), nothing},
		"whole":        {body(`return new({"done": 1}) if [type(n) for n in z["value"]["n"]] == ["int", "float", "int"] else fail("no")`), nothing},
		"no-act":       {body(`return new({"done": 1}) if sorted(input) == ["parts", "value"] and sorted(f) == ["handle", "parts", "value"] and input["value"] == "step" else fail("no")`), nothing},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			w := start(t, "core-"+name, "-cores", folder(t, map[string]string{"c.star": row.source}))
			frame := w.lookAt("ai", "c", nil).State
			q := act("ai", "c", frame, object{"n": list{1.0, 1.5, 1e20}})
			a := w.do(q)
			switch row.want {
			case ok:
				if a["failed"] != nil || a["state"] == nil || a["done"] != 1.0 {
					t.Fatal(a)
				}
			case nothing:
				if a["failed"] != nil || a["state"] != nil || a["done"] != 1.0 || a["frame"] != frame {
					t.Fatal(a)
				}
			default:
				if why, _ := a["failed"].(string); !strings.Contains(why, row.want) || len(a) != 3 {
					t.Fatalf("want a failure about %q, got %v", row.want, a)
				}
				same(t, "places", len(w.lookAt("ai", "c", nil).Places), 0)
			}
			same(t, "a retry", w.do(q), a)
			w.stop()
			w.verifies()
			// The log shows why, and what was returned.
			l := logOf(t, w.data())
			c := l.at(l.crossings[1].N + 1)
			z := l.handles[c.Z]
			returned := map[string]any{"throws": nil, "both": "ask", "infinite": `{"value": {"done": +inf}, "parts": []}`, "function": "<function run>"}
			if want, is := returned[name]; is {
				got := z.field("returned")
				if o, isObject := got.(object); isObject {
					if o["value"].(object)["ask"] != "read" {
						t.Fatal(got)
					}
				} else if got != want {
					t.Fatalf("returned %v", got)
				}
			}
		})
	}
}

func TestStateHandle(t *testing.T) {
	source := body(`
if z["value"] == 1:
    return new({"done": 1, "put": {"b": 0, "a": 1, "\uFF01": 1, "\U0001F600": 0, "e": None}}, [new("B"), new("A")])
return new({"done": 1, "put": {"a": 0, "c": 1, "b": [None, 0], "n*": 0}}, [new("B"), x["handle"]])`)
	w := start(t, "state-handle", "-cores", folder(t, map[string]string{"c.star": source}))
	s0 := w.lookAt("ai", "c", nil)
	same(t, "the first state", s0.State, nameOf(object{"state": "c"}))
	r1 := into[struct{ State string }](t, w.do(act("ai", "c", s0.State, 1.0)))
	A, B := nameOf("A"), nameOf("B")
	pair := func(was, wasAct, now, nowAct any) list { return list{list{was, wasAct}, list{now, nowAct}} }
	same(t, "its next", r1.State, nameOf(object{"act": 2.0, "by": "ai", "put": object{
		"a": pair(nil, 0, 1, 2), "b": pair(nil, 0, 2, 2), "e": pair(nil, 0, nil, 2),
		"\U0001F600": pair(nil, 0, 2, 2), "\uFF01": pair(nil, 0, 1, 2)}}, s0.State, A, B))
	v := w.lookAt("ai", "c", nil)
	same(t, "in canonical order", v.names(), []string{"a", "b", "\U0001F600", "\uFF01"})
	r2 := into[struct {
		State string
		Act   int
	}](t, w.do(act("ai", "c", r1.State, 2.0)))
	n := r2.Act
	same(t, "the next", r2.State, nameOf(object{"act": n, "by": "ai", "put": object{
		"a": pair(1, 2, 2, n), "b": pair(2, 2, nil, 0), "c": pair(nil, 0, 0, n),
		"n" + at(n): pair(nil, 0, 2, n)}}, r1.State, A, B))
	v = w.lookAt("ai", "c", nil)
	same(t, "names", v.names(), []string{"a", "\U0001F600", "\uFF01", "c", "n" + at(n)})
	if _, ok := v.Handles[r1.State]; !ok {
		t.Fatal("a state that a place holds is shown")
	}
	if _, ok := v.Handles[s0.State]; ok {
		t.Fatal("what is under a state is not")
	}
	old := w.lookAt("ai", "c", r1.State)
	same(t, "an older state", old.names(), []string{"a", "b", "\U0001F600", "\uFF01"})
	same(t, "mine then", old.Mine, []int{2})
	w.stop()
	w.verifies()
}

// Every way of asking, and who answers.
func TestAsked(t *testing.T) {
	source := body(`
if memory["value"] == None:
    return new({"ask": z["value"]["ask"]}, [new("m", [x["handle"]]), new(z["value"]["request"])])
return new({"done": {"z": z["value"], "parts": len(z["parts"]), "f": f["value"], "memory": memory["parts"] != []}})`)
	missing := object{"actor": "ai", "name": "missing", "command": []string{"/no/such/program"}}
	killed := object{"actor": "ai", "name": "killed", "command": []string{"/bin/sh", "-c", "kill -9 $$"}}
	echo := object{"actor": "ai", "name": "echo", "command": []string{"/bin/cat"}}
	says := object{"actor": "ai", "name": "says", "command": []string{"/bin/echo", "$HOME", "not json"}}
	big := object{"actor": "ai", "name": "big", "command": []string{"/bin/echo", "9007199254740993"}}
	bytes := object{"actor": "ai", "name": "bytes", "command": []string{"/usr/bin/printf", `\377`}}
	quiet := object{"actor": "ai", "name": "quiet", "command": []string{"/usr/bin/true"}}
	other := object{"actor": "human", "name": "theirs", "command": []string{"/usr/bin/true"}}
	w := start(t, "asked", "-cores", folder(t, map[string]string{"c.star": source}),
		"-grants", grantsFile(t, missing, killed, echo, says, big, bytes, quiet, other))
	frame := w.lookAt("ai", "c", nil).State
	said := func(text any) object { return object{"exit": 0.0, "output": text, "stderr": ""} }
	for _, row := range []struct {
		ask     string
		request any
		want    any // or a key
	}{
		{"read", object{"read": list{"b", "a", "a"}}, object{"a": list{nil, 0.0}, "b": list{nil, 0.0}}},
		{"read", object{"read": list{}}, object{}},
		{"read", object{"read": "a"}, "denied"},
		{"read", object{"read": list{1.0}}, "denied"},
		{"read", object{"read": list{}, "also": 1.0}, "denied"},
		{"read", nil, "denied"},
		{"read", object{"change": 2.0}, "denied"},
		{"change", object{"change": 2.0}, nil},
		{"change", object{"change": -1.0}, nil},
		{"change", object{"change": 1.5}, "denied"},
		{"change", object{"change": "2"}, "denied"},
		{"put", object{}, "denied"},
		{"look", object{}, "denied"},
		{"theirs", 1.0, "denied"},
		{"missing", 1.0, "unrun"},
		{"killed", 1.0, "unrun"},
		{"echo", object{"b": 1.0, "a": "é\u2028"}, said(object{"value": object{"b": 1.0, "a": "é\u2028"}, "parts": list{}})},
		{"says", 1.0, said("$HOME not json\n")},
		{"big", 1.0, said("9007199254740993\n")},
		{"bytes", 1.0, said("\uFFFD")},
		{"quiet", 1.0, said("")},
	} {
		r := into[result](t, w.do(act("ai", "c", frame, object{"ask": row.ask, "request": row.request})))
		got := r.Done["z"]
		if key, is := row.want.(string); is {
			o, _ := got.(object)
			if text, _ := o[key].(string); text == "" || len(o) != 1 {
				t.Fatalf("%v: want %s, got %+v", row, key, r)
			}
		} else {
			same(t, fmt.Sprint(row.ask, row.request), got, row.want)
		}
		same(t, "memory", r.Done["memory"], any(true))
	}
	w.stop()
	w.verifies()
}

// What the host cannot do is an error, and nothing is recorded.
func TestHostErrors(t *testing.T) {
	w := start(t, "host-errors")
	v := w.look("human")
	r := w.does("landed", "human", stroke(1, 1, 2, 2))
	look := func(change object) object {
		q := object{"op": "look", "by": "human", "core": "canvas"}
		for key, v := range change {
			q[key] = v
		}
		return q
	}
	deep := any(1.0)
	for range 1001 {
		deep = list{deep}
	}
	draw := func(change object) object {
		q := act("human", "canvas", v.State, stroke(1, 1, 2, 2))
		for key, v := range change {
			q[key] = v
		}
		return q
	}
	w.fails(look(object{"by": ""}), "by is")
	w.fails(look(object{"by": strings.Repeat("é", 101)}), "by is")
	w.fails(look(object{"by": 1.0}), "by is")
	w.fails(look(object{"core": "nope"}), "no core")
	w.fails(look(object{"state": "h/00"}), "not a state")
	w.fails(look(object{"state": nameOf(stroke(1, 1, 2, 2))}), "not a state")
	w.fails(look(object{"op": "undo"}), "op is")
	w.fails(draw(object{"id": strings.Repeat("é", 201)}), "id is")
	w.fails(draw(object{"frame": nil}), "not a state")
	w.fails(draw(object{"frame": nameOf(stroke(1, 1, 2, 2))}), "not a state")
	w.fails(draw(object{"by": "ai"}), "not shown")
	w.fails(draw(object{"core": "nope"}), "no core")
	w.fails(draw(object{"core": "outbox"}), "not a state of outbox")
	w.fails(draw(object{"made": nil}), "made is")
	w.fails(draw(object{"made": object{"parts": list{}}}), "made is")
	w.fails(draw(object{"made": object{"value": 1.0, "also": 1.0}}), "made is")
	w.fails(draw(object{"made": object{"value": 1.0, "parts": "x"}}), "list of names")
	w.fails(draw(object{"made": object{"value": 1.0, "parts": list{"h/00"}}}), "not recorded")
	w.fails(draw(object{"made": object{"value": deep}}), "deep")
	w.fails(draw(object{"id": r.ID, "made": object{"value": 1.0}}), "used for another act")
	before := w.stats()
	for line, id := range map[string]any{
		`{`:                                  nil,
		`[]`:                                 nil,
		`{"op":"stats"}`:                     nil,
		`{"op":"stats","id":""}`:             "",
		`{"op":"stats","id":7}`:              7.0,
		`{"op":"stats","id":"a"} {}`:         nil,
		"{\"op\":\"stats\",\"id\":\"\xff\"}": nil,
		`{"op":"look","by":"\ud800","core":"canvas","id":"a"}`:                     "a",
		`{"op":"look","by":"human","core":"canvas","id":"a","x":9007199254740993}`: "a",
		`{"op":"look","by":"human","core":"canvas","id":"a","x":1e999}`:            "a",
	} {
		w.raw(line)
		a := w.next()
		if a["error"] == nil || a["id"] != id {
			t.Fatalf("%s: %v", line, a)
		}
	}
	same(t, "nothing was recorded", w.stats(), before)
	w.do(look(object{"by": strings.Repeat("😀", 100), "id": strings.Repeat("😀", 200)}))

	// A retry of an act that was made from an unknown part is still an error, and parts tell acts apart.
	w.fails(object{"id": r.ID, "op": "act", "by": "human", "core": "canvas", "frame": r.Frame, "made": object{"value": stroke(1, 1, 2, 2), "parts": list{v.State}}}, "another act")
	w.stop()
	w.verifies()
}

// Every kind of made, sensible or not.
func TestCanvasGestures(t *testing.T) {
	w := start(t, "canvas-gestures")
	r := w.does("landed", "human", stroke(1, 1, 2, 2))
	p, mark := at(r.Act), nameOf(stroke(1, 1, 2, 2))
	theirs := w.does("landed", "ai", stroke(5, 5, 6, 6))
	lost := w.does("lost", "human", erase("nowhere"), mark)
	with := func(key string, v any) object { o := stroke(1, 1, 2, 2); o[key] = v; return o }
	frame := w.look("human").State
	for name, row := range map[string]struct {
		value any
		parts []string
	}{
		"nothing": {nil, nil}, "text": {"x", nil}, "empty": {object{}, nil},
		"one point": {stroke(1, 1), nil}, "no points": {with("points", nil), nil}, "a flat point": {with("points", list{list{1.0}, list{1.0, 2.0}}), nil},
		"a text point": {with("points", list{list{"1", 2.0}, list{1.0, 2.0}}), nil}, "a true point": {with("points", list{list{true, 2.0}, list{1.0, 2.0}}), nil},
		"color name": {with("color", "red"), nil}, "short color": {with("color", "#fff"), nil}, "color letters": {with("color", "#gggggg"), nil},
		"size 0": {with("size", 0.0), nil}, "size below 0": {with("size", -1.0), nil}, "size text": {with("size", "4"), nil},
		"more": {with("more", 1.0), nil}, "a mark with parts": {stroke(1, 1, 2, 2), []string{mark}},
		"erase nothing": {erase(), nil}, "erase no list": {object{"erase": p}, []string{mark}}, "erase number": {object{"erase": list{1.0}}, []string{mark}},
		"erase twice": {erase(p, p), []string{mark, mark}}, "erase no parts": {erase(p), nil}, "erase more parts": {erase(p), []string{mark, mark}},
		"erase lost":      {erase(fmt.Sprintf("lost/#%d", lost.Act)), []string{mark}},
		"combine nothing": {object{"combine": list{}, "as": 1.0}, nil}, "combine without as": {object{"combine": list{p}}, []string{mark}},
		"undo text": {object{"undo": "1"}, nil}, "undo half": {object{"undo": 1.5}, nil}, "undo with parts": {undo(r.Act), []string{mark}},
		"undo a look": {undo(1), nil}, "undo what is not": {undo(10000), nil}, "undo theirs": {undo(theirs.Act), nil}, "undo 0": {undo(0), nil},
	} {
		got := w.act("human", frame, row.value, row.parts...)
		if why, _ := got.Done["refused"].(string); why == "" || got.State != "" || got.Frame != frame {
			t.Fatalf("%s: want it refused, got %+v", name, got)
		}
	}
	for name, row := range map[string]struct {
		value any
		parts []string
	}{
		"another handle":     {erase(p), []string{nameOf(stroke(5, 5, 6, 6))}},
		"combine over empty": {object{"combine": list{p, "nowhere"}, "as": nil}, []string{mark, mark}},
	} {
		got := w.act("human", frame, row.value, row.parts...)
		if got.Done["lost"] == nil {
			t.Fatalf("%s: want it lost, got %+v", name, got)
		}
		v := w.look("human")
		same(t, name, v.Handles[v.at(fmt.Sprintf("lost/#%d", got.Act))].Parts, []string{nameOf(row.value, row.parts...), mark})
	}
	// Two equal strokes are combined: each is a part.
	r2 := w.does("landed", "human", stroke(1, 1, 2, 2))
	c := w.does("landed", "human", object{"combine": []string{at(r2.Act), p}, "as": nil}, mark, mark)
	v := w.look("human")
	same(t, "both", v.Handles[v.at(at(c.Act))].Parts, []string{mark, mark})
	w.does("undone", "human", undo(c.Act))
	w.does("landed", "human", with("color", "#ABCdef"))
	w.stop()
	w.verifies()
}

func TestOutbox(t *testing.T) {
	flags, _ := runs(t, "human", "")
	w := start(t, "outbox", flags...)
	for _, value := range []any{nil, object{"send": 1.0}, object{"send": 1.0, "to": 2.0}, object{"send": 1.0, "to": "read"}, object{"send": 1.0, "to": "nobody"}} {
		if r := into[result](t, w.do(w.outbox("human", value))); r.Done["refused"] == nil || r.State != "" {
			t.Fatalf("%v: %+v", value, r)
		}
	}
	w.stop()
	w.verifies()
}

// Whoever's act lands on a state they never saw is not shown the next one by it.
func TestFrames(t *testing.T) {
	w := start(t, "frames")
	h, ai := w.look("human"), w.look("ai")
	a := w.act("human", h.State, stroke(1, 1, 2, 2))
	same(t, "it knows what it made", a.Frame, a.State)
	q := act("ai", "canvas", ai.State, stroke(1, 1, 2, 3))
	b := into[result](t, w.do(q))
	same(t, "it did not see this", b.Frame, ai.State)
	w.fails(act("ai", "canvas", b.State, stroke(1, 1, 2, 4)), "not shown")
	w.fails(act("human", "canvas", b.State, stroke(1, 1, 2, 4)), "not shown")
	w.look("ai")
	q["id"] = b.ID
	same(t, "a retry says what was said, though it has looked since", into[result](t, w.do(q)), b)
	c := w.act("ai", b.State, stroke(1, 1, 2, 4))
	same(t, "now it knows", c.Frame, c.State)
	w.restart()
	w.act("ai", c.Frame, stroke(1, 1, 2, 5))
	w.stop()
	w.verifies()
}

func TestStartErrors(t *testing.T) {
	w := newWorld(t, "")
	row := object{"actor": "a", "name": "n", "command": []string{"x"}}
	with := func(key string, v any) object {
		o := object{}
		for k, v := range row {
			o[k] = v
		}
		o[key] = v
		return o
	}
	for _, rows := range [][]object{{with("name", "read")}, {with("name", "change")}, {with("name", "")}, {with("actor", "")},
		{with("command", []string{})}, {with("more", 1)}, {row, row}} {
		w.flags = []string{"-grants", grantsFile(t, rows...)}
		w.refusesToOpen("grants")
	}
	w.flags = []string{"-cores", folder(t, map[string]string{"c.star": "\xff"})}
	w.refusesToOpen("Unicode")
	w.flags = []string{"-cores", "/no/such/folder"}
	w.refusesToOpen("no such")
	if _, err := os.Stat(w.path); err == nil {
		t.Fatal("it made a log")
	}
	w.flags = nil
	w.start()
	w.look("human")
	second := *w
	second.refusesToOpen("has a supervisor already")
	w.stop()
}

func TestRequestsAtOnce(t *testing.T) {
	w := start(t, "requests-at-once")
	frame := w.look("human").State
	var ids []string
	for i := range 200 {
		ids = append(ids, w.ask(act("human", "canvas", frame, stroke(0, 0, 1, float64(i)))))
	}
	for i, id := range ids { // no command, so in order
		if a := w.next(); a["id"] != id {
			t.Fatalf("%d: %v", i, a)
		}
	}
	same(t, "strokes", len(w.look("human").Places), 200)
	w.stop()
}

// The canonical form is what JSON.stringify writes. Node is asked, if it is there.
func TestNumbersAndTextsAsJavaScript(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("no node")
	}
	r := rand.New(rand.NewSource(1))
	values := list{0.0, math.Copysign(0, -1), 1e21, 1e20, 123456789012345680000.0, 1e-6, 1e-7, 1.5e-9, 5e-324, math.MaxFloat64, 1e23,
		"\u0000\b\t\n\v\f\r\u001f\u007f\"\\/<>&\u2028\u2029é😀", object{"\uFF01": 1.0, "😀": 2.0, "a": 3.0, "": 4.0, "10": 5.0, "9": 6.0}}
	for range 20000 {
		if f := math.Float64frombits(r.Uint64()); !math.IsNaN(f) && !math.IsInf(f, 0) {
			values = append(values, f)
		}
		values = append(values, math.Round(r.Float64()*1e6)/1e3)
	}
	ours, err := encode(values)
	if err != nil {
		t.Fatal(err)
	}
	const script = `const v = JSON.parse(require('fs').readFileSync(0));
const sort = v => Array.isArray(v) ? '[' + v.map(sort).join(',') + ']' : v && typeof v == 'object' ? '{' + Object.keys(v).sort().map(k => JSON.stringify(k) + ':' + sort(v[k])).join(',') + '}' : JSON.stringify(v);
process.stdout.write(sort(v))`
	cmd := exec.Command(node, "-e", script)
	cmd.Stdin = strings.NewReader(string(ours))
	theirs, err := cmd.Output()
	if err != nil {
		t.Skip(err)
	}
	if string(theirs) != string(ours) {
		for i := range ours {
			if i >= len(theirs) || ours[i] != theirs[i] {
				t.Fatalf("ours %.60s, theirs %.60s", ours[i:], theirs[min(i, len(theirs)):])
			}
		}
	}
	back, err := decode(ours)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := encode(back)
	same(t, "read again", string(again), string(ours))
}

func TestExactNumbers(t *testing.T) {
	for digits, want := range map[string]string{
		"0.1": "0.1", "-0": "0", "-0.0e5": "0", "1.50": "1.5", "1E2": "100", "100e-2": "1", "0e999999999999": "0", "1e23": "1e+23",
		"9007199254740992": "9007199254740992", "18446744073709551616": "18446744073709552000",
		"0.1000000000000000055511151231257827021181583404541015625": "0.1",
		"9007199254740993": "", "1e999": "", "1e-999": "", "1e-99999999999": "", "0.10000000000000001": "", "1.0000000000000001": "",
	} {
		f, err := exactNumber(digits)
		if want == "" {
			if err == nil {
				t.Errorf("%s became %v", digits, f)
			}
			continue
		}
		if b, _ := encode(f); err != nil || string(b) != want {
			t.Errorf("%s: want %s, got %s, %v", digits, want, b, err)
		}
	}
	for text, ok := range map[string]bool{`"\ud83d\ude00"`: true, `"\\ud800"`: true, `"\ud800"`: false, `"\ud800x"`: false, `"\udc00\ud800"`: false, `"\ud800\ud800"`: false} {
		if _, err := decode([]byte(text)); (err == nil) != ok {
			t.Errorf("%s: %v", text, err)
		}
	}
}
