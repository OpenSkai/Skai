package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// The first entries of a log, written out by hand.
func TestTheLogAsWritten(t *testing.T) {
	w := newWorld(t, "the-log-as-written", "-actor", "me", "-grants",
		grantsFile(t, edits("ai", "canvas"), object{"actor": "me", "name": "post", "command": []string{"/bin/cat", "-u"}}))
	w.start()
	v := w.look("human")
	mark := stroke(1, 1, 2, 2)
	q := act("human", v, mark)
	q["id"] = "first"
	w.do(q)
	v2 := w.look("human")
	w.do(act("human", v2, erase("#4"), nameOf(mark)))
	w.stop()

	l := logOf(t, w.data())
	canvas, outbox := l.config.cores["canvas"], l.config.cores["outbox"]
	command := nameOf(object{"command": list{"/bin/cat", "-u"}, "name": "post"})
	config := nameOf(object{"log": l.config.log, "cores": object{"canvas": 0, "outbox": 1}, "commands": list{list{"me", 2}},
		"edits": list{list{"ai", "canvas"}}, "studio": nil, "actor": "me"}, canvas, outbox, command)
	null := nameOf(nil)
	op := func(name string) string { return nameOf(object{"supervisor": name}) }
	human := nameOf(object{"actor": "human"})
	first := nameOf(object{"state": "canvas"})
	view := func(follow bool, state string) string {
		return nameOf(object{"to": "human", "version": 1, "follow": follow}, state)
	}
	scene := func(state string) string {
		return nameOf(object{"scene": object{"view": list{1, 0, 0}, "brush": object{"size": 4}}, "pending": list{}}, state)
	}
	markName := nameOf(mark)
	landed := nameOf(object{"done": object{"landed": "*"}, "put": object{"*": 0}}, markName)
	state := nameOf(object{"act": 4, "by": "human", "put": object{"#4": list{list{nil, 0}, list{1, 4}}}}, first, markName)
	made := nameOf(erase("#4"), markName)
	ask := func(name string) string { return nameOf(object{name: list{"#4"}}) }
	held := nameOf(object{"#4": list{0, 4}}, markName)
	want := []object{
		{"n": 1, "f": op("boot"), "x": null, "z": config},
		{"n": 2, "f": op("session"), "x": nameOf(object{"to": "human"}, config), "z": human},
		{"n": 3, "f": op("look"), "x": view(false, first), "z": first, "session": "s2"},
		{"n": 4, "f": human, "x": scene(first), "z": markName, "id": "first", "session": "s2", "delivery": 3},
		{"n": 5, "f": canvas, "x": nameOf("step", null, human, scene(first), markName), "z": landed, "after": 4},
		{"n": 6, "f": op("put"), "x": nameOf(object{"act": 4, "by": "human"}, first, landed), "z": state, "after": 5},
		{"n": 7, "f": op("look"), "x": view(false, state), "z": state, "session": "s2"},
		{"n": 8, "f": human, "x": scene(state), "z": made, "id": l.at(8).ID, "session": "s2", "delivery": 7},
	}
	for i, o := range want {
		got, _ := encode(l.at(i + 1).json())
		wanted, _ := encode(plain(numbers(o)))
		same(t, "a crossing", string(got), string(wanted))
	}
	// Then: seen and read, each with its request, and a put that is given only what was read.
	kinds := []string{}
	for _, c := range l.crossings[8:] {
		kinds = append(kinds, kind(l.handles[c.F]))
	}
	same(t, "what follows", kinds, []string{"core", "seen", "core", "read", "core", "put"})
	same(t, "seen", []string{l.at(10).X, l.at(10).Z}, []string{nameOf("then", scene(state), ask("seen")), held})
	same(t, "read", []string{l.at(12).X, l.at(12).Z}, []string{nameOf("now", state, ask("read")), held})
	same(t, "put", l.handles[l.at(14).X].Parts, []string{state, l.at(13).Z, held})
	w.wrote("the crossings of its log", w.kept, func() (out list) {
		for _, c := range l.crossings {
			out = append(out, c.json())
		}
		return out
	}())
	w.verifies()
}

// The 101st ask goes to authority, whatever it is.
func TestTheLastAsk(t *testing.T) {
	core := body(`
n = 0 if memory["value"] == None else memory["value"]
if n == STOP: return new({"done": n})
return new({"ask": "read"}, [new(n + 1), new({"read": []})])`)
	w := start(t, "the-last-ask", "-cores", folder(t, map[string]string{"hundred.star": "STOP = 100\n" + core, "more.star": "STOP = 101\n" + core}))
	same(t, "100 asks", w.do(act("ai", w.lookAt("ai", "hundred", nil), 1.0))["done"], any(100.0))
	if a := w.do(act("ai", w.lookAt("ai", "more", nil), 1.0)); a["failed"] == nil {
		t.Fatal(a)
	}
	decided := w.decided()
	same(t, "decided", len(decided), 1)
	if !strings.HasPrefix(decided[0], `{"actor":"ai","ask":101,"asked":"read"} -> {"failed":`) {
		t.Fatal(decided)
	}
	w.stop()
	w.verifies()
}

// Views that one entry gives rise to are in the order the sessions were opened.
func TestOrderOfViews(t *testing.T) {
	w := start(t, "order-of-views")
	var last view
	for _, by := range []string{"third", "ai", "human"} {
		w.session(by)
	}
	for _, by := range []string{"human", "third", "ai"} {
		last = w.looks(object{"session": w.session(by), "core": "canvas", "follow": true})
		w.reports(last)
	}
	before := w.stats()
	w.act("ai", last, stroke(1, 1, 2, 2))
	same(t, "one sync", w.stats()["syncs"].(float64)-before["syncs"].(float64), 1.0)
	for _, by := range []string{"third", "ai", "human"} {
		same(t, "whose", w.shown().Session, w.session(by))
	}
	w.stop()
	w.verifies()
}

// Somebody drives a supervisor that has a Studio, and goes away without reading.
func TestTheHostGoesAway(t *testing.T) {
	w := withStudio(t, "the-host-goes-away")
	p := w.studio()
	w.closeOut()
	w.raw(`{"id":"a","op":"stats"}`)
	w.raw(`{"id":"b","op":"stats"}`)
	w.stdin.Close()
	v := p.looksAt("canvas")
	p.act("human", v, stroke(1, 1, 2, 2))
	p.do(object{"op": "close"})
	p.raw("!exit 0")
	same(t, "how it ended", w.ends(), 0)
}

// Where a sentence can be read in two ways: the same input, by each reading. The first is what
// the program does.
func TestReadings(t *testing.T) {
	reading := func(spec, name string, input, output any) {
		w := &world{peer: &peer{t: t}}
		w.about(spec)
		w.wrote(name, input, output)
	}

	spec := "`parts` never repeats one: they are in order of first use, going through places in canonical key order"
	read := settings{actor: "human"}
	var err error
	if read.cores, err = readCores(""); err != nil {
		t.Fatal(err)
	}
	command, _ := commandHandle("post", []string{"/bin/cat"})
	read.commands = []granted{{"human", command}}
	read.studio, _ = studioHandle([]string{"/bin/studio"})
	made := read.configuration(strings.Repeat("0", 32))
	config := made[len(made)-1]
	input := object{"cores": list{read.cores["canvas"].Name, read.cores["outbox"].Name}, "commands": list{command.Name}, "studio": read.studio.Name}
	reading(spec, "configuration: parts as the table names them, cores, commands, Studio", input, json.RawMessage(config.text))
	v := config.Value.(object)
	byKey := handle(with(v, object{"commands": list{list{"human", 0.0}}, "cores": object{"canvas": 1.0, "outbox": 2.0}}),
		command.Name, read.cores["canvas"].Name, read.cores["outbox"].Name, read.studio.Name)
	reading(spec, "configuration: parts by the canonical order of its keys, commands, cores, Studio", input, json.RawMessage(byKey.text))

	spec = "values nested more than 1,000 deep"
	levels := func(n int) any {
		v := any(1.0)
		for range n {
			v = list{v}
		}
		return v
	}
	for _, n := range []int{999, 1000, 1001} {
		_, err := newHandle(levels(n))
		reading(spec, "depth: only lists and objects are levels", object{"lists around a number": n}, err == nil)
		reading(spec, "depth: the number inside is a level too", object{"lists around a number": n}, n+1 <= maxDepth)
	}

	spec = "`[null, 0]` being what a place held before it was ever filled"
	w := newWorld(t, "", "-grants", grantsFile(t, editors()...), "-cores", folder(t, map[string]string{"c.star": body(`return new({"done": 1, "put": {"p": [None, 0] if z["value"] == "back" else 0}}, [new("x")])`)}))
	w.quiet = true
	w.start()
	w.do(act("ai", w.lookAt("ai", "c", nil), "fill"))
	a := w.do(act("ai", w.lookAt("ai", "c", nil), "back"))
	was := object{"p was": "filled by an act", "put": object{"p": list{nil, 0}}}
	reading(spec, "[null, 0]: may be said of a place that is filled now, for the first state had it so", was, with(a, object{"id": nil}))
	reading(spec, "[null, 0]: may only be said of a place that was never filled", was, object{"failed": "act 0 did not leave p so"})
	if a["state"] == nil {
		t.Fatal(a)
	}

	spec = `{"value": {"signal": name}, "parts": []}`
	reading(spec, "signal: the name of the constant", 9, unix.SignalName(syscall.SIGKILL))
	reading(spec, "signal: the system's text", 9, syscall.SIGKILL.String())

	spec = "A line that is not JSON"
	line := "{\"id\":\"a\",\"op\":\"stats\",\"x\":\"\xff\"}"
	var lenient struct{ ID any }
	if err := json.Unmarshal([]byte(line), &lenient); err != nil {
		t.Fatal(err)
	}
	reading(spec, "not JSON: bytes that are not UTF-8 are not, so there is no id", fmt.Sprintf("%q", line), object{"id": idOf([]byte(line))})
	reading(spec, "not JSON: only the grammar counts, so there is an id", fmt.Sprintf("%q", line), object{"id": lenient.ID})

	spec = "It prints `{\"n\",\"broken\": why}` for each that does not"
	misnumbered := (&Entry{Seq: 1, Crossings: []Crossing{{N: 7, F: "h/f", X: "h/x", Z: "h/z"}}}).line()
	_, err = readEntry(misnumbered, 1)
	var b *breach
	if !errors.As(err, &b) {
		t.Fatal(err)
	}
	reading(spec, "broken: n is where the crossing stands", string(misnumbered), object{"n": b.n, "broken": b.why})
	reading(spec, "broken: n is what the crossing says", string(misnumbered), object{"n": 7, "broken": b.why})

	spec = "A line is at most 4 MiB"
	for _, n := range []int{maxLine - 1, maxLine} {
		reading(spec, "line: its newline is not counted", object{"bytes before the newline": n}, n <= maxLine)
		reading(spec, "line: its newline is counted", object{"bytes before the newline": n}, n+1 <= maxLine)
	}
}

func (w *world) closeOut() {
	if err := w.stdout.(*os.File).Close(); err != nil {
		w.t.Fatal(err)
	}
}
