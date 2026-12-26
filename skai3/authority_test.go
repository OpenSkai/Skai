package main

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// decided lists what authority said in a log, in order.
func (w *world) decided() []string {
	w.t.Helper()
	l := logOf(w.t, w.data())
	out := []string{}
	for _, c := range l.crossings {
		if c.F == authority.Name {
			x, _ := encode(l.handles[c.X].Value)
			z, _ := encode(l.handles[c.Z].Value)
			out = append(out, string(x)+" -> "+string(z))
		}
	}
	w.wrote("what authority decided", w.kept, out)
	return out
}

func TestS21NoGrantToEdit(t *testing.T) {
	w := start(t, "s21-no-grant-to-edit", "-grants", grantsFile(t))
	a := w.does("landed", "human", stroke(1, 1, 2, 2))
	mark := nameOf(stroke(1, 1, 2, 2))
	r := w.act("ai", w.look("ai"), erase(at(a.Act)), mark)
	if !strings.Contains(r.Failed, "not granted") || !strings.Contains(r.Failed, at(a.Act)) || r.State != "" || r.Done != nil {
		t.Fatalf("%+v", r)
	}
	same(t, "places", w.look("human").names(), []string{at(a.Act)})
	want := fmt.Sprintf(`{"act":%d,"actor":"ai","edit":"canvas"} -> {"failed":%q}`, r.Act, r.Failed)
	same(t, "decided", w.decided(), []string{want})

	b := w.does("landed", "ai", stroke(5, 5, 6, 6))
	e := w.does("erased", "ai", erase(at(b.Act)), nameOf(stroke(5, 5, 6, 6)))
	u := w.does("undone", "ai", undo(e.Act))
	w.does("undone", "ai", undo(u.Act))
	w.does("lost", "ai", undo(b.Act)) // it is empty now, by another act of its own
	same(t, "decided", len(w.decided()), 1)
	w.stop()
	w.verifies()
}

func TestS22UndoWithoutTheGrant(t *testing.T) {
	w := start(t, "s22-undo-without-the-grant")
	a := w.does("landed", "human", stroke(1, 1, 2, 2))
	mark := nameOf(stroke(1, 1, 2, 2))
	e := w.does("erased", "ai", erase(at(a.Act)), mark)
	same(t, "decided", w.decided(), []string{fmt.Sprintf(`{"act":%d,"actor":"ai","edit":"canvas"} -> {"granted":["%s"]}`, e.Act, at(a.Act))})
	w.stop()
	w.flags = []string{"-grants", grantsFile(t, edits("human", "canvas"))}
	w.start()
	u := w.does("undone", "ai", undo(e.Act))
	same(t, "A is back", w.look("ai").at(at(a.Act)), mark)
	if r := w.act("ai", w.look("ai"), undo(u.Act)); !strings.Contains(r.Failed, "not granted") {
		t.Fatalf("%+v", r)
	}
	same(t, "A is there", w.look("ai").at(at(a.Act)), mark)
	same(t, "decided", len(w.decided()), 2)
	w.stop()
	w.verifies()
}

// What is as somebody left it, and is put again just so, changes nothing of theirs.
func TestWhoIsAsked(t *testing.T) {
	core := body(`
if memory["value"] == None: return new({"ask": "read"}, [new(z["value"], z["parts"]), new({"read": ["p", "q"]})])
how, parts = memory["value"], []
put = {}
for place, what in how.items():
    index, act = z["value"].get(place, [None, 0])
    if what == "same": put[place], parts = [None if index == None else len(parts), act], parts + ([] if index == None else [z["parts"][index]])
    if what == "again": put[place], parts = None if index == None else len(parts), parts + ([] if index == None else [z["parts"][index]])
    if what == "new": put[place], parts = len(parts), parts + [new("new", [])]
    if what == "empty": put[place] = None
return new({"done": 1, "put": put}, parts)`)
	flags := []string{"-cores", folder(t, map[string]string{"c.star": core}), "-grants", grantsFile(t, edits("ai", "d"))}
	w := start(t, "who-is-asked", flags...)
	does := func(by string, how object, asked bool) {
		t.Helper()
		v := w.lookAt(by, "c", nil)
		before := len(w.decided())
		r := w.do(act(by, v, how))
		if (r["failed"] != nil) != asked || (len(w.decided()) > before) != asked {
			t.Fatalf("%v by %s: %v", how, by, r)
		}
	}
	does("human", object{"p": "new"}, false) // nobody left it so
	does("human", object{"p": "again"}, false)
	does("ai", object{"p": "same"}, false) // it would hold the same, left by the same
	does("ai", object{"p": "again"}, true) // by another act
	does("ai", object{"p": "new"}, true)
	does("ai", object{"p": "empty"}, true)
	does("ai", object{"p": "same", "q": "new"}, false)
	does("ai", object{"p": "same", "q": "empty"}, false)
	does("human", object{"q": "new"}, true) // that it is empty is what the AI left
	does("human", object{"p": "empty", "q": "same"}, false)
	w.stop()
	w.verifies()
}

// rebuilt writes a log again with other handles in it, whatever names them following along.
func (w *world) rebuilt(data []byte, change func(h *Handle, c []Crossing) (any, []string)) {
	w.t.Helper()
	now := map[string]string{}
	w.changed(data, func(entries []*Entry) []*Entry {
		for _, e := range entries {
			var handles []*Handle
			for _, h := range e.Handles {
				value, parts := change(h, e.Crossings)
				named := []string{}
				for _, part := range parts {
					if now[part] != "" {
						part = now[part]
					}
					named = append(named, part)
				}
				made, err := newHandle(value, named...)
				w.must(err)
				now[h.Name] = made.Name
				handles = append(handles, made)
			}
			e.Handles = handles
			for i := range e.Crossings {
				c := &e.Crossings[i]
				c.F, c.X, c.Z = now[c.F], now[c.X], now[c.Z]
			}
		}
		return entries
	})
}

func TestS34ChangedDecisions(t *testing.T) {
	flags, _ := runs(t, "human", "")
	w := start(t, "s34-before-the-changes", flags...)
	a := w.does("landed", "human", stroke(1, 1, 2, 2))
	w.does("erased", "ai", erase(at(a.Act)), nameOf(stroke(1, 1, 2, 2)))
	w.do(w.outbox("human", object{"send": 1.0, "to": "post"}))
	w.do(w.outbox("ai", object{"send": 1.0, "to": "post"}))
	w.stop()
	w.verifies()
	data := w.data()
	isConfig := func(h *Handle) bool { return h.field("cores") != nil }
	with := func(v any, key string, to any) any { o := with(v.(object), object{key: to}); return o }
	for name, row := range map[string]struct {
		change func(h *Handle) (any, []string)
		why    string // what is reported, among other things
	}{
		"a-denial-becomes-a-grant": {func(h *Handle) (any, []string) {
			if h.field("denied") != nil {
				return object{"granted": "post"}, h.Parts
			}
			return h.Value, h.Parts
		}, "again"},
		"an-edit-becomes-a-failure": {func(h *Handle) (any, []string) {
			if _, ok := h.field("granted").(list); ok {
				return object{"failed": "no"}, h.Parts
			}
			return h.Value, h.Parts
		}, "again"},
		"an-edit-out-of-the-configuration": {func(h *Handle) (any, []string) {
			if isConfig(h) {
				return with(h.Value, "edits", list{}), h.Parts
			}
			return h.Value, h.Parts
		}, "again"},
		"a-command-out-of-the-configuration": {func(h *Handle) (any, []string) {
			if isConfig(h) {
				return with(h.Value, "commands", list{}), h.Parts
			}
			return h.Value, h.Parts
		}, "again"},
		"another-core-in-the-configuration": {func(h *Handle) (any, []string) {
			if !isConfig(h) {
				return h.Value, h.Parts
			}
			// The outbox under the name of the canvas is no configuration, so the names are swapped.
			cores := h.field("cores").(object)
			return with(h.Value, "cores", object{"canvas": cores["outbox"], "outbox": cores["canvas"]}), h.Parts
		}, "not a configuration"},
		"a-session-of-another-actor": {func(h *Handle) (any, []string) {
			if o, _ := h.Value.(object); len(h.Parts) == 1 && has(o, "to") && o["to"] == "ai" {
				return object{"to": "third"}, h.Parts
			}
			return h.Value, h.Parts
		}, "again"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "s34-"+name)
			w.rebuilt(data, func(h *Handle, _ []Crossing) (any, []string) { return row.change(h) })
			reported(t, w, data, row.why)
		})
	}

	// These change what a crossing names, and not what is in a handle.
	t.Run("another-source", func(t *testing.T) {
		w := newWorld(t, "s34-another-source")
		w.changed(data, func(entries []*Entry) []*Entry {
			return each(entries, func(e *Entry, c *Crossing, l *Log) {
				if f := l.handles[c.F]; kind(f) == "core" && f.str("core") == "canvas" {
					other, _ := coreHandle("canvas", f.str("source")+"\n")
					if l.handles[other.Name] == nil {
						e.Handles, l.handles[other.Name] = append(e.Handles, other), other
					}
					c.F = other.Name
				}
			})
		})
		reported(t, w, data, "something else acts")
	})
	t.Run("a-view-of-another-state", func(t *testing.T) {
		w := newWorld(t, "s34-a-view-of-another-state")
		first := 0
		w.changed(data, func(entries []*Entry) []*Entry {
			return each(entries, func(e *Entry, c *Crossing, l *Log) {
				if c.ID == "" {
					return
				}
				if by := l.handles[c.F].str("actor"); by == "human" && first == 0 {
					first = c.Delivery
				} else if by == "human" {
					c.Delivery = first
				}
			})
		})
		reported(t, w, data, "another state than its view")
	})
}

// reported checks that verify finds a changed log, that says why, and that nothing changes it.
func reported(t *testing.T, w *world, was []byte, why string) {
	t.Helper()
	w.spec = sentence("TestS34ChangedDecisions")
	if string(w.data()) == string(was) {
		t.Fatal("nothing was changed")
	}
	v := again(t, w.path)
	w.wrote("verify", w.kept, object{"lines": v.lines, "code": v.code})
	said := false
	for _, line := range v.lines {
		text, _ := line["broken"].(string)
		_, differs := line["again"]
		said = said || why == "again" && differs || text != "" && strings.Contains(text, why)
	}
	if v.code != 1 || !said {
		t.Fatalf("code %d, about %q: %v", v.code, why, v.lines)
	}
	if _, err := os.Stat(w.path); err != nil {
		t.Fatal(err)
	}
}
