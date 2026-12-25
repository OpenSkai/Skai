package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

type grantedPage struct {
	t       *testing.T
	e       *Engine
	session string
	v       object
}

func policyFile(t *testing.T, policy string) string {
	return filepath.Join(folder(t, map[string]string{"policy.json": policy}), "policy.json")
}

func openPage(t *testing.T, path, by, core, dir, policy string) *grantedPage {
	t.Helper()
	e, err := NewConfiguredEngine(path, by, core, dir, policy)
	engineCheck(t, err)
	t.Cleanup(func() {
		if e.failed == nil {
			_ = e.Close()
		}
	})
	session, n, err := e.Launch("/studio")
	engineCheck(t, err)
	engineCheck(t, e.Outcome(n, 42, ""))
	_, data, err := e.Prepare(session)
	engineCheck(t, err)
	return &grantedPage{t, e, session, studioObject(t, data)}
}

func (p *grantedPage) send(id string, value any, parts ...string) object {
	p.t.Helper()
	return p.submit(sceneRequest(p.v, id, value, parts...))
}

func (p *grantedPage) submit(req object) object {
	p.t.Helper()
	data, err := json.Marshal(req)
	engineCheck(p.t, err)
	answer, _, view, _, err := p.e.Act(p.session, data, 0)
	engineCheck(p.t, err)
	if view != nil {
		p.v = studioObject(p.t, view)
	}
	return studioObject(p.t, answer)
}

func (p *grantedPage) put(id string, value any, parts ...string) int {
	p.t.Helper()
	before := p.v["state"]
	answer := p.send(id, value, parts...)
	n, ok := whole(answer["act"])
	if !ok || answer["state"] == nil || answer["state"] != p.v["state"] || answer["state"] == before {
		p.t.Fatalf("%s did not commit: %v", id, answer)
	}
	return n
}

func (p *grantedPage) denied(id string, value any, parts ...string) {
	p.t.Helper()
	before := p.v["state"]
	answer := p.send(id, value, parts...)
	if answer["failed"] == nil || answer["state"] != nil || p.v["state"] != before {
		p.t.Fatalf("%s expected denied edit, got %v", id, answer)
	}
}

func replayDrawing(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	engineCheck(t, err)
	var report bytes.Buffer
	if ok, err := verify(path, &Programs{}, &report); !ok || err != nil {
		t.Fatalf("replay: %v %s", err, report.String())
	}
	return data
}

func decisions(l *Log, op string) []Crossing {
	var matches []Crossing
	for _, c := range l.crossings {
		if c.F == authority.Name && l.handles[c.X].str("operation") == op {
			matches = append(matches, c)
		}
	}
	return matches
}

func TestV2EditRevocation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	mark := stroke(0, 1, 2, 3)
	b := openPage(t, path, "B", "canvas", "", "")
	original := b.put("original", mark)
	place := at(original)
	held := b.e.s.log.places["canvas"].now().holds(place)
	engineCheck(t, b.e.Close())

	a := openPage(t, path, "A", "canvas", "", "")
	// Identical marks share a handle. Only the producing act distinguishes ownership.
	own := a.put("own", mark)
	a.denied("mixed", object{"combine": []string{at(own), place}, "as": "pair"}, held.handle, held.handle)
	if len(a.v["places"].(list)) != 2 {
		t.Fatal("partial combine")
	}
	engineCheck(t, a.e.Close())

	policy := policyFile(t, `{"grants":{"A":{"canvas":{"edit-others":true}}},"commands":{}}`)
	a = openPage(t, path, "A", "canvas", "", policy)
	deletion := a.put("allowed", erase(place), held.handle)
	engineCheck(t, a.e.Close())

	revoked := policyFile(t, `{"grants":{"A":{"canvas":{}}},"commands":{}}`)
	a = openPage(t, path, "A", "canvas", "", revoked)
	state := a.e.s.log.places["canvas"]
	if got := state.now().holds(place); got != (Held{"", deletion}) {
		t.Fatalf("tombstone = %+v", got)
	}
	restore := a.put("restore", undo(deletion))
	if got := state.now().holds(place); got != held {
		t.Fatalf("restored %+v, want %+v", got, held)
	}
	a.denied("redo", undo(restore))
	engineCheck(t, a.e.Close())

	data := replayDrawing(t, path)
	l := logOf(t, data)
	edits := decisions(l, "edit-others")
	if len(edits) != 3 {
		t.Fatalf("edit decisions = %v", edits)
	}
	for i, c := range edits {
		x := l.handles[c.X]
		if x.str("actor") != "A" || x.str("core") != "canvas" || x.field("granted") != (i == 1) || x.field("producers").(object)[place] != num(original) {
			t.Fatalf("decision %d: %v", i, x.Value)
		}
	}
	// A forged denial on a granted edit, and a forged grant on a denied one.
	for _, i := range []int{1, 2} {
		rejectRewrite(t, data, edits[i].N, func(e *Entry, changed *Crossing) { changed.Z = edits[i-1].Z })
	}
	// Supply the editor's own producing act for B's place.
	rejectRewrite(t, data, edits[0].N, func(e *Entry, c *Crossing) {
		for i, h := range e.Handles {
			if h.Name == c.X {
				h.field("producers").(object)[place] = num(own)
				e.Handles[i] = handle(h.Value, h.Parts...)
				c.X = e.Handles[i].Name
			}
		}
	})
}

func TestV2Tombstone(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	dir := folder(t, map[string]string{"slot.star": `def run(input):
    made = input["parts"][3]
    index = None if made["value"] == "clear" else 0
    return {"value": {"done": True, "put": {"p": index}}, "parts": [made["handle"]]}
`})
	b := openPage(t, path, "B", "slot", dir, "")
	b.put("set", "set")
	deletion := b.put("clear", "clear")
	engineCheck(t, b.e.Close())
	a := openPage(t, path, "A", "slot", dir, "")
	a.denied("reuse", "set")
	engineCheck(t, a.e.Close())
	l := logOf(t, replayDrawing(t, path))
	edits := decisions(l, "edit-others")
	if len(edits) != 1 || l.handles[edits[0].X].field("producers").(object)["p"] != num(deletion) {
		t.Fatalf("wrong owner for empty p: %v", edits)
	}
}

// Reframe every entry, including the altered one, to test semantic checks.
func rejectRewrite(t *testing.T, data []byte, n int, change func(*Entry, *Crossing)) {
	t.Helper()
	forged := []byte(headerV2)
	for _, e := range entriesOf(t, data) {
		for i, c := range e.Crossings {
			if c.N == n {
				change(e, &e.Crossings[i])
			}
		}
		forged = append(forged, e.line()...)
	}
	if bytes.Equal(forged, data) {
		t.Fatal("mutation had no effect")
	}
	entriesOf(t, forged)
	path := filepath.Join(t.TempDir(), "forged")
	engineCheck(t, os.WriteFile(path, forged, 0600))
	if _, _, err := readLog(forged); err == nil {
		t.Errorf("opened altered crossing %d", n)
	}
	var report bytes.Buffer
	if ok, _ := verify(path, &Programs{}, &report); ok {
		t.Errorf("verified altered crossing %d: %s", n, report.String())
	}
}

func TestV2BootSourceAndLastState(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	dir := folder(t, map[string]string{"slot.star": `def run(input):
    return {"value": {"done": True, "put": {"p": 0}}, "parts": [input["parts"][3]["handle"]]}
`})
	p := openPage(t, path, "A", "slot", dir, "")
	// Changing a file after boot cannot change which source runs.
	engineCheck(t, os.WriteFile(filepath.Join(dir, "slot.star"), []byte("invalid program!"), 0600))
	_, _, err := p.e.Prepare(p.session)
	engineCheck(t, err)
	req := sceneRequest(p.v, "final", "hello")
	data, err := encode(req)
	engineCheck(t, err)
	// Hold the next view so no later Prepared points at the state being forged.
	answer, _, view, _, err := p.e.Act(p.session, data, 2)
	engineCheck(t, err)
	if studioObject(t, answer)["state"] == nil || view != nil {
		t.Fatal(string(answer))
	}
	engineCheck(t, p.e.Close())
	data = replayDrawing(t, path)
	l := logOf(t, data)
	n := l.acts["final"]
	core := l.at(l.follower[n])
	rejectRewrite(t, data, core.N, func(e *Entry, c *Crossing) {
		// Same behavior, distinct source. Re-execution alone cannot catch this.
		swapped, err := coreHandle("slot", l.handles[c.F].str("source")+"\n# swapped")
		engineCheck(t, err)
		e.Handles = append(e.Handles, swapped)
		c.F = swapped.Name
	})
	rejectRewrite(t, data, n, func(e *Entry, c *Crossing) {
		other := actor("B")
		e.Handles = append(e.Handles, other)
		c.F = other.Name
	})
	rejectRewrite(t, data, l.follower[core.N], func(e *Entry, c *Crossing) {
		if c.F != put.Name {
			t.Fatal("expected put")
		}
		for i, h := range e.Handles {
			if h.Name == c.Z {
				places := h.field("put").(object)
				places["q"] = places["p"]
				delete(places, "p")
				e.Handles[i] = handle(h.Value, h.Parts...)
				c.Z = e.Handles[i].Name
			}
		}
	})
}

func TestV2SessionAndCommandGrants(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	count := filepath.Join(t.TempDir(), "calls")
	tool := filepath.Join(folder(t, map[string]string{"tool": "#!/bin/sh\necho called >> \"$1\"\necho 17\n"}), "tool")
	policy, err := json.Marshal(object{"grants": object{"A": object{"outbox": object{"commands": []string{"export"}}}, "B": object{"outbox": object{}}}, "commands": object{"export": []string{tool, count}}})
	engineCheck(t, err)
	grants := policyFile(t, string(policy))
	e, err := NewConfiguredEngine(path, "A", "canvas", "", grants)
	engineCheck(t, err)
	if _, _, err = e.Launch("/studio"); err == nil {
		t.Fatal("allowed session on wrong core")
	}
	engineCheck(t, e.Close())
	b := openPage(t, path, "B", "outbox", "", grants)
	send := object{"to": "export", "send": "test"}
	if answer := b.send("denied", send); answer["done"].(object)["refused"] == nil || answer["state"] != nil {
		t.Fatal(answer)
	}
	engineCheck(t, b.e.Close())
	if _, err := os.Stat(count); !os.IsNotExist(err) {
		t.Fatal("denied command ran", err)
	}
	a := openPage(t, path, "A", "outbox", "", grants)
	a.put("allowed", send)
	// Re-using a known ID under a spoofed actor may not disclose the result.
	a.v["by"] = "B"
	if answer := a.send("allowed", send); answer["error"] == nil || answer["act"] != nil {
		t.Fatal(answer)
	}
	engineCheck(t, a.e.Close())
	data := replayDrawing(t, path)
	l := logOf(t, data)
	sessions := decisions(l, "session")
	commands := decisions(l, "command")
	if len(sessions) != 3 || len(commands) != 2 {
		t.Fatal(sessions, commands)
	}
	for _, cases := range [][]Crossing{sessions, commands} {
		for i, c := range cases {
			if l.handles[c.X].field("granted") != (i != 0) {
				t.Fatal(l.handles[c.X].Value)
			}
		}
	}
	// Swap answers independently of the boot, inputs and later effects.
	rejectRewrite(t, data, sessions[2].N, func(e *Entry, c *Crossing) { c.Z = sessions[0].Z })
	rejectRewrite(t, data, commands[1].N, func(e *Entry, c *Crossing) { c.Z = commands[0].Z })
	start := l.at(l.follower[commands[1].N])
	bound, err := commandHandle("export", []string{tool, count})
	engineCheck(t, err)
	if start.F != bound.Name || l.result[start.N] == 0 {
		t.Fatal("wrong command binding", start)
	}
	rejectRewrite(t, data, start.N, func(e *Entry, c *Crossing) {
		other, err := commandHandle("export", []string{"/bin/echo", "17"})
		engineCheck(t, err)
		e.Handles = append(e.Handles, other)
		c.F = other.Name
	})
	lines, err := os.ReadFile(count)
	engineCheck(t, err)
	if string(lines) != "called\n" {
		t.Fatal("command ran more than once", string(lines))
	}
}

func TestV2InventedProducer(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	dir := folder(t, map[string]string{"slot.star": `def run(input):
    made = input["parts"][3]
    place, producer, value = made["value"]
    index = 0 if producer == None else [0, producer]
    return {"value": {"done": True, "put": {place: index}}, "parts": [{"value": value, "parts": []}]}
`})
	p := openPage(t, path, "A", "slot", dir, "")
	n := p.put("real", list{"p", nil, "same"})
	p.denied("zero", list{"q", 0, "same"})
	p.denied("non-act", list{"q", 1, "same"})
	p.denied("different-place", list{"q", n, "same"})
	p.denied("different-value", list{"p", n, "other"})
	engineCheck(t, p.e.Close())
	replayDrawing(t, path)
}
