package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func sceneRequest(v object, id string, value any, parts ...string) object {
	return object{
		"op": "act", "id": id, "by": v["by"], "drawing": v["drawing"],
		"session": v["session"], "delivery": v["delivery"], "core": v["core"],
		"scene": object{
			"value": object{"scene": object{"view": object{}, "brush": object{}}, "pending": list{}},
			"parts": list{v["state"]},
		},
		"made": object{"value": value, "parts": texts(parts)},
	}
}

func TestV2SceneGesture(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	p := openPage(t, path, "A", "canvas", "", "")
	down := p.v
	mark := stroke(1, 2, 3, 4)
	req := sceneRequest(down, "gesture", mark)
	value := req["scene"].(object)["value"].(object)
	value["scene"] = object{"view": object{"zoom": num(3)}, "brush": object{"size": num(4)}}
	value["pending"] = list{"one", "two"}
	// Both overlays land and newer views arrive between pen down and pen up.
	p.put("one", mark)
	p.put("two", mark)
	a := p.submit(req)
	if a["state"] == nil || a["frame"] != down["state"] || a["delivery"] != down["delivery"] {
		t.Fatal(a)
	}
	engineCheck(t, p.e.Close())
	data := replayDrawing(t, path)
	l := logOf(t, data)
	c := l.at(l.acts["gesture"])
	same(t, "frozen scene", c.X, nameOf(value, down["state"].(string)))
	same(t, "delivery", num(c.Delivery), down["delivery"])
	same(t, "first step", l.handles[l.at(l.follower[c.N]).X].Parts[2], c.X)
	rejectRewrite(t, data, c.N, func(_ *Entry, c *Crossing) { c.Delivery++ })
}

func TestV2SceneInvalid(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	mark := stroke(1, 2, 3, 4)
	b := openPage(t, path, "B", "canvas", "", "")
	b.put("other", mark)
	engineCheck(t, b.e.Close())
	q := openPage(t, path, "A", "outbox", "", "")
	q.send("foreign", object{})
	engineCheck(t, q.e.Close())
	p := openPage(t, path, "A", "canvas", "", "")
	old := p.v
	p.put("one", mark)
	p.put("two", mark)
	syncs := p.e.s.file.syncs
	check := func(req object) {
		t.Helper()
		a := p.submit(req)
		if a["error"] == nil || p.e.s.file.syncs != syncs {
			t.Fatalf("invalid request %v returned %v", req, a)
		}
	}
	for _, pending := range []list{{"unknown"}, {"other"}, {"foreign"}, {"bad"}, {"one", "one"}, {"two", "one"}, {nil}} {
		req := sceneRequest(p.v, "bad", mark)
		req["scene"].(object)["value"].(object)["pending"] = pending
		check(req)
	}
	for _, parts := range []list{{}, {p.v["state"], old["state"]}, {old["state"]}, {nameOf(mark)}, {q.v["state"]}} {
		req := sceneRequest(p.v, "bad", mark)
		req["scene"].(object)["parts"] = parts
		check(req)
	}
	req := sceneRequest(p.v, "bad", mark)
	req["delivery"] = old["delivery"]
	check(req)
	engineCheck(t, p.e.Close())
	replayDrawing(t, path)
}

func TestV2SceneAcrossSessions(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	for _, id := range []string{"first", "second"} {
		p := openPage(t, path, "A", "canvas", "", "")
		req := sceneRequest(p.v, id, object{})
		req["scene"].(object)["value"].(object)["scene"].(object)["view"] = nil
		if a := p.submit(req); a["done"].(object)["refused"] == nil {
			t.Fatal(a)
		}
		engineCheck(t, p.e.Close())
	}
	l := logOf(t, replayDrawing(t, path))
	a, b := l.at(l.acts["first"]), l.at(l.acts["second"])
	if a.N == b.N || a.Session == b.Session || a.X != b.X || a.Z != b.Z {
		t.Fatalf("equal scenes in distinct sessions: %+v %+v", a, b)
	}
}

func TestV2SceneTarget(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	p := openPage(t, path, "A", "canvas", "", "")
	mark := stroke(1, 2, 3, 4)
	h := nameOf(mark)
	first := at(p.put("first", mark))
	old := p.v
	second := at(p.put("second", mark))
	current := p.v
	// The mark exists in the old scene, but only at first. An overlay
	// cannot make second targetable, even with the right handle.
	for _, req := range []object{
		sceneRequest(old, "absent", erase(second), h),
		sceneRequest(old, "mixed", object{"combine": []string{first, second}, "as": "pair"}, h, h),
	} {
		req["scene"].(object)["value"].(object)["pending"] = list{"second"}
		if a := p.submit(req); a["done"].(object)["refused"] == nil || a["state"] != nil {
			t.Fatal(a)
		}
	}
	p.put("erase", erase(second), h)
	after := p.v
	a := p.submit(sceneRequest(current, "race", erase(second), h))
	if a["done"].(object)["lost"] == nil || a["state"] == nil {
		t.Fatal(a)
	}
	engineCheck(t, p.e.Close())
	data := replayDrawing(t, path)
	l := logOf(t, data)
	var emptyAnswer string
	for _, id := range []string{"absent", "mixed", "race"} {
		var checks []string
		var seenAnswer string
		for n := l.follower[l.acts[id]]; n != 0; n = l.follower[n] {
			c := l.at(n)
			k := kind(l.handles[c.F])
			if k == "seen" || k == "read" {
				checks = append(checks, k, l.handles[c.X].Parts[0])
				if k == "seen" {
					seenAnswer = c.Z
					if id == "absent" {
						emptyAnswer = c.Z
					}
					if id == "race" {
						rejectRewrite(t, data, n, func(_ *Entry, c *Crossing) { c.Z = emptyAnswer })
					}
				}
				if id == "race" && k == "read" {
					rejectRewrite(t, data, n, func(_ *Entry, c *Crossing) { c.Z = seenAnswer })
				}
			}
		}
		want := []string{"seen", old["state"].(string)}
		if id == "race" {
			want = []string{"seen", current["state"].(string), "read", after["state"].(string)}
		}
		same(t, id, checks, want)
	}
}

func TestV2SceneProducer(t *testing.T) {
	// The normal canvas allocates a fresh place for each stroke. Add one
	// operation to repaint an existing place under a new producer.
	source, err := builtIn.ReadFile("cores/canvas.star")
	engineCheck(t, err)
	canvas := strings.Replace(string(source), "def run(input):", `def run(input):
    made = input["parts"][3]
    if input["parts"][0]["value"] == None and "repaint" in made["value"]:
        return done(True, {made["value"]["repaint"]: 0}, made["parts"])`, 1)
	path := filepath.Join(t.TempDir(), "drawing")
	p := openPage(t, path, "A", "canvas", folder(t, map[string]string{"canvas.star": canvas}), "")
	mark := stroke(1, 2, 3, 4)
	h := nameOf(mark)
	n := p.put("original", mark)
	place := at(n)
	down := p.v
	p.put("clear", erase(place), h)
	newAct := p.put("repaint", object{"repaint": place}, h)
	// Undo must compare producers even though the original handle is back.
	if a := p.send("undo", undo(n)); a["done"].(object)["lost"] == nil {
		t.Fatal(a)
	}
	same(t, "new producer", p.e.s.log.places["canvas"].now().holds(place), Held{h, newAct})
	// Erase compares handles. The old producer in seen cannot invalidate
	// the later read of the same handle with a different producer.
	a := p.submit(sceneRequest(down, "erase", erase(place), h))
	if a["done"].(object)["erased"] == nil || a["state"] == nil {
		t.Fatal(a)
	}
	engineCheck(t, p.e.Close())
	replayDrawing(t, path)
}

func TestV2SceneCombine(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	p := openPage(t, path, "A", "canvas", "", "")
	a, b := stroke(1, 2, 3, 4), stroke(5, 6, 7, 8)
	i, j := p.put("a", a), p.put("b", b)
	x, y := at(i), at(j)
	pair := object{"combine": []string{x, y}, "as": "pair"}
	if reply := p.send("swapped", pair, nameOf(b), nameOf(a)); reply["done"].(object)["refused"] == nil {
		t.Fatal(reply)
	}
	n := p.put("join", pair, nameOf(a), nameOf(b))
	held := func(place string) Held { return p.e.s.log.places["canvas"].now().holds(place) }
	combined := held(at(n))
	if combined.handle == "" || combined.act != n {
		t.Fatal(combined)
	}
	check := func() {
		t.Helper()
		same(t, x, held(x), Held{"", n})
		same(t, y, held(y), Held{"", n})
		same(t, at(n), held(at(n)), combined)
	}
	check()
	restore := p.put("restore", undo(n))
	same(t, x, held(x), Held{nameOf(a), i})
	same(t, y, held(y), Held{nameOf(b), j})
	same(t, at(n), held(at(n)), Held{})
	engineCheck(t, p.e.Close())
	p = openPage(t, path, "A", "canvas", "", "")
	p.put("redo", undo(restore))
	check()
	engineCheck(t, p.e.Close())
	replayDrawing(t, path)
}
