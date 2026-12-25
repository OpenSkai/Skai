package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestV2Retry(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	p := openPage(t, path, "A", "canvas", "", "")
	mark := stroke(1, 2, 3, 4)
	down := p.v
	first := sceneRequest(down, "one", mark)
	original := p.submit(first)
	refused := sceneRequest(down, "refused", object{})
	refusal := p.submit(refused)
	pending := sceneRequest(down, "later", mark)
	pending["dependencies"] = list{"one"}
	p.put("two", mark)
	head := p.v["state"]
	engineCheck(t, p.e.Close())

	q := openPage(t, path, "A", "canvas", "", "")
	if q.session == p.session || q.v["state"] != head {
		t.Fatal(q.v)
	}
	// Both pages numbered their first delivery 1. An old act cannot
	// acknowledge the new delivery, even when it first commits here.
	replay := func(req object) object {
		t.Helper()
		data, err := json.Marshal(req)
		engineCheck(t, err)
		a, d, v, i, err := q.e.Act(q.session, data, 1)
		engineCheck(t, err)
		if i != 0 || d != 0 || v != nil || q.e.v.live(q.session).reported[1] {
			t.Fatal("advanced live delivery")
		}
		return studioObject(t, a)
	}
	syncs := q.e.s.file.syncs
	for _, pair := range [][2]object{{first, original}, {refused, refusal}} {
		got := replay(pair[0])
		pair[1]["session"] = q.session
		same(t, "old outcome", got, pair[1])
	}
	if q.e.s.file.syncs != syncs {
		t.Fatal("new work on a committed retry")
	}
	got := replay(pending)
	if got["frame"] != down["state"] || got["state"] == nil || got["session"] != q.session {
		t.Fatal(got)
	}
	engineCheck(t, q.e.Installed(q.session, 1))
	again := q.submit(first)
	if again["state"] != original["state"] || q.v["state"] != got["state"] || len(q.v["places"].(list)) != 3 {
		t.Fatal("retry rolled back the page")
	}
	engineCheck(t, q.e.Close())
	data := replayDrawing(t, path)
	l := logOf(t, data)
	c := l.at(l.acts["later"])
	if c.Receiving != q.session || c.Session != p.session || len(c.Dependencies) != 1 {
		t.Fatal(c)
	}
	rejectRewrite(t, data, c.N, func(_ *Entry, c *Crossing) { c.Receiving = p.session })
	rejectRewrite(t, data, c.N, func(_ *Entry, c *Crossing) { c.Dependencies = []string{"later"} })

	r := openPage(t, path, "A", "canvas", "", "")
	for _, change := range []func(object){
		func(o object) { delete(o, "dependencies") },
		func(o object) { o["dependencies"] = list{"two"} },
		func(o object) { o["dependencies"] = list{"two", "one"} },
		func(o object) { o["dependencies"] = list{"refused"} },
		func(o object) { o["session"] = r.session },
		func(o object) { o["delivery"] = num(2) },
		func(o object) { o["drawing"] = "foreign" },
		func(o object) { o["by"] = "B" },
		func(o object) { o["core"] = "outbox" },
		func(o object) { o["made"].(object)["value"] = nil },
		func(o object) { delete(o["made"].(object), "parts") },
		func(o object) { o["made"].(object)["parts"] = list{nameOf(mark)} },
		func(o object) { o["scene"].(object)["value"].(object)["scene"].(object)["view"] = nil },
		func(o object) { o["scene"].(object)["value"].(object)["pending"] = list{"one"} },
		func(o object) { o["receiving"] = r.session },
	} {
		req := sceneRequest(down, "later", mark)
		req["dependencies"] = list{"one"}
		change(req)
		if a := r.submit(req); a["error"] == nil || a["conflict"] != true || a["act"] != nil {
			t.Fatal(req, a)
		}
	}
	same(t, "recovered answer", r.submit(pending)["act"], got["act"])
	engineCheck(t, r.e.Close())
	foreign := openPage(t, path, "B", "canvas", "", "")
	first["by"] = "B"
	if a := foreign.submit(first); a["error"] == nil || a["act"] != nil {
		t.Fatal(a)
	}
	first["id"] = "new"
	if a := foreign.submit(first); a["error"] == nil || a["act"] != nil {
		t.Fatal(a)
	}
	engineCheck(t, foreign.e.Close())
	replayDrawing(t, path)
}

func TestV2RetryUnknownSync(t *testing.T) {
	for _, lost := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "drawing")
		e, s, v := studioTest(t, path)
		request := testStroke(t, v, "lost-answer", num(0))
		prefix := e.s.file.synced
		e.s.file.disk = v2FailSync{e.s.file.disk}
		a, _, _, _, err := e.Act(s, request, 1)
		if a != nil || err == nil {
			t.Fatal("failed sync published")
		}
		// A speculative in-memory act must remain inaccessible on this engine.
		a, _, _, _, err = e.Act(s, request, 1)
		if a != nil || err == nil || e.Close() == nil {
			t.Fatal("failed sync published")
		}
		if lost {
			engineCheck(t, os.Truncate(path, prefix))
		}
		e, s, v = studioTest(t, path)
		if (len(v["history"].(list)) == 0) != lost {
			t.Fatal(v)
		}
		a, _, view, implicit, err := e.Act(s, request, 0)
		engineCheck(t, err)
		if implicit != 0 || studioObject(t, a)["state"] == nil || len(studioObject(t, view)["history"].(list)) != 1 {
			t.Fatal(string(a))
		}
		engineCheck(t, e.Close())
		replayDrawing(t, path)
	}
}

func TestV2RetryCommand(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	policy := policyFile(t, `{"grants":{"A":{"outbox":{"commands":["send"]}}},"commands":{"send":["/bin/cat"]}}`)
	p := openPage(t, path, "A", "outbox", "", policy)
	send := object{"to": "send", "send": "hello"}
	req := sceneRequest(p.v, "once", send)
	data, err := encode(req)
	engineCheck(t, err)
	queue := p.e.SuspendCommands()
	for range 3 {
		a, _, _, _, err := p.e.Act(p.session, data, 0)
		engineCheck(t, err)
		if a != nil {
			t.Fatal(string(a))
		}
	}
	var original []byte
	for i := range 3 {
		select {
		case resume := <-queue:
			a, _, _, err := resume(0)
			engineCheck(t, err)
			if i == 0 {
				original = a
			}
			if !bytes.Equal(original, a) || studioObject(t, a)["state"] == nil {
				t.Fatal(string(a))
			}
		case <-time.After(3 * time.Second):
			t.Fatal("duplicate did not join")
		}
	}
	// Stop immediately after a durable intent without ever dispatching.
	p.e.s.suspend = func(int, *Handle, *Handle) {}
	open := sceneRequest(p.v, "unknown", send)
	data, err = encode(open)
	engineCheck(t, err)
	a, _, _, _, err := p.e.Act(p.session, data, 0)
	engineCheck(t, err)
	if a != nil {
		t.Fatal(string(a))
	}
	uncommitted := sceneRequest(p.v, "waiting", send)
	engineCheck(t, p.e.Close())
	q := openPage(t, path, "A", "outbox", "", policyFile(t, `{"grants":{"A":{"outbox":{}}},"commands":{}}`))
	if a := q.submit(req); a["state"] == nil {
		t.Fatal(a)
	}
	if a := q.submit(open); a["unresolved"] == nil {
		t.Fatal(a)
	}
	if a := q.submit(uncommitted); a["done"].(object)["refused"] == nil {
		t.Fatal(a)
	}
	engineCheck(t, q.e.Close())
	l := logOf(t, replayDrawing(t, path))
	if len(l.open()) != 1 || len(decisions(l, "command")) != 3 {
		t.Fatal(l.open(), decisions(l, "command"))
	}
}
