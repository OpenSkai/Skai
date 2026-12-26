package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestS25TheReportIsLost(t *testing.T) {
	w := start(t, "s25-the-report-is-lost")
	v := w.look("human")
	// The page has it installed, and says so to nobody.
	if logOf(t, w.data()).views[v.View].installed {
		t.Fatal("nobody said so")
	}
	r := w.act("human", v, stroke(1, 1, 2, 2))
	if r.State == "" {
		t.Fatalf("%+v", r)
	}
	if !logOf(t, w.data()).views[v.View].installed {
		t.Fatal("the act says so")
	}
	// Said afterwards, or twice, it is ignored.
	for range 2 {
		w.reports(v)
	}
	before := len(logOf(t, w.data()).crossings)
	w.act("human", v, stroke(1, 1, 2, 3))
	for _, c := range logOf(t, w.data()).crossings[before:] {
		if c.F == page("human").Name {
			t.Fatal("it was reported again")
		}
	}
	w.stop()
	w.verifies()
}

// reports says that a view was installed.
func (p *peer) reports(v view) {
	line := object{"op": "installed", "session": v.Session, "view": v.View}
	p.world.wrote("installed", line, nil)
	b, _ := json.Marshal(line)
	p.raw(string(b))
}

// Reports wait for the next entry, go first in it, and are written at the end if there is none.
func TestReports(t *testing.T) {
	w := start(t, "reports")
	h, ai := w.look("human"), w.look("ai")
	before := w.stats()
	w.reports(h)
	w.reports(h)
	w.reports(ai)
	other := h
	other.Session = ai.Session // not that session's
	w.reports(other)
	other.Session = "s99"
	w.reports(other)
	other = h
	other.View = 99
	w.reports(other)
	w.raw(`{"op":"installed"}`)
	same(t, "nothing is written yet", w.stats(), before)
	w.act("ai", ai, stroke(1, 1, 2, 2))
	entries := entriesOf(t, w.data())
	last := entries[len(entries)-1]
	same(t, "who reported", []string{last.Crossings[0].F, last.Crossings[1].F}, []string{page("human").Name, actor("ai").Name})
	same(t, "the act is its own report", last.Crossings[1].Delivery, ai.View)
	v := w.look("human")
	w.reports(v)
	w.stop()
	entries = entriesOf(t, w.data())
	last = entries[len(entries)-1]
	same(t, "the last entry", []any{len(last.Crossings), last.Crossings[0].Delivery}, []any{1, v.View})
	w.verifies()
}

func TestS26ActsThatNameSomethingElse(t *testing.T) {
	w := start(t, "s26-acts-that-name-something-else")
	first := w.look("human")
	theirs := w.look("ai")
	w.do(object{"op": "open", "by": "human", "id": "second"})
	second := viewOf(t, w.do(object{"op": "look", "core": "canvas", "session": func() string {
		l := logOf(t, w.data())
		return sessionName(l.booted + 5) // the boot, two sessions and two views, then this
	}()}))
	w.does("landed", "ai", stroke(1, 1, 2, 2))
	later := w.look("human")
	mark := stroke(5, 5, 6, 6)
	q := act("human", first, mark)
	w.fails(with(q, object{"session": second.Session}), "not a view of")
	w.fails(with(q, object{"delivery": second.View}), "not a view of")
	w.fails(with(q, object{"session": theirs.Session, "delivery": theirs.View}), "not a view of")
	w.fails(with(q, object{"delivery": 1000}), "not a view of")
	w.fails(with(q, object{"scene": sceneFrom(later)}), "another state")
	w.fails(with(q, object{"delivery": later.View}), "another state")
	w.do(q)
	w.stop()
	w.verifies()
}

func TestS33SentAgain(t *testing.T) {
	w := withStudio(t, "s33-sent-again")
	p := w.studio()
	v := p.looksAt("canvas")
	q := act("human", v, stroke(1, 1, 2, 2))
	p.ask(q)
	within(t, 5*time.Second, "it is in the log", func() bool { return logOf(t, w.data()).acts[q["id"].(string)] != 0 })
	p.raw("!exit 1") // with the answer not read
	w.wrote("act, and the answer was lost", q, nil)

	p = w.studio()
	a := p.do(q)
	same(t, "the act", a["act"], any(float64(logOf(t, w.data()).acts[q["id"].(string)])))
	before := p.stats()
	same(t, "and again", p.do(q), a)
	same(t, "nothing twice", p.stats(), before)
	now := p.looksAt("canvas")
	same(t, "places", now.names(), []string{at(int(a["act"].(float64)))})
	p.fails(with(q, object{"scene": sceneFrom(v, "another")}), "another act")
	p.fails(with(q, object{"scene": sceneFrom(now)}), "another state")
	p.fails(with(q, object{"session": now.Session}), "not a view of")
	p.fails(with(q, object{"session": now.Session, "delivery": now.View, "scene": sceneFrom(now)}), "another act")
	p.fails(with(q, object{"made": object{"value": stroke(1, 1, 2, 3)}}), "another act")

	// One that never arrived is a first time, in the session it was made in.
	late := act("human", v, stroke(1, 1, 2, 4))
	late["id"] = "late"
	r := into[result](t, p.do(late))
	same(t, "places", p.looksAt("canvas").names(), []string{at(int(a["act"].(float64))), at(r.Act)})
	p.do(object{"op": "close"})
	p.raw("!exit 0")
	same(t, "how it ended", w.ends(), 0)
	w.start()
	p = w.studio()
	same(t, "after a restart", p.do(q), a)
	p.do(object{"op": "close"})
	p.raw("!exit 0")
	w.ends()
	w.verifies()
}

func TestBusy(t *testing.T) {
	fifo := filepath.Join(t.TempDir(), "fifo")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	row := object{"actor": "human", "name": "wait", "command": []string{"/bin/cat", fifo}}
	w := start(t, "busy", "-grants", grantsFile(t, append(editors(), row)...))
	v := w.lookAt("human", "outbox", nil)
	canvas := w.look("human")
	w.session("ai")
	var ids []string
	for range maxWaiting {
		ids = append(ids, w.ask(act("human", v, object{"send": 1.0, "to": "wait"})))
	}
	q := act("human", canvas, stroke(1, 1, 2, 2))
	same(t, "one more", w.do(q)["error"], any("busy"))
	same(t, "a look too", w.do(object{"op": "look", "session": v.Session, "core": "canvas"})["error"], any("busy"))
	same(t, "and another session", w.do(object{"op": "open", "by": "human"})["error"], any("busy"))
	same(t, "and a retry", w.do(with(act("human", v, object{"send": 1.0, "to": "wait"}), object{"id": ids[0]}))["error"], any("busy"))
	same(t, "open", len(w.stats()["open"].([]any)), maxWaiting)
	w.does("landed", "ai", stroke(1, 1, 2, 2))
	done := make(chan bool)
	go func() { // let every one of them end
		for {
			select {
			case <-done:
				return
			default:
				if f, err := os.OpenFile(fifo, os.O_RDWR, 0); err == nil {
					time.Sleep(20 * time.Millisecond)
					f.Close()
				}
			}
		}
	}()
	for _, id := range ids {
		if a := w.wait(id); a == nil || a["done"] == nil {
			t.Fatal(a)
		}
	}
	close(done)
	if a := w.do(q); a["state"] == nil {
		t.Fatalf("it may be sent again: %v", a)
	}
	w.stop()
	w.verifies()
}

// studioOrGone is the next Studio, or nil if the supervisor ends before there is one.
func (w *world) studioOrGone(gone <-chan struct{}) *peer {
	for {
		w.listens.(*net.TCPListener).SetDeadline(time.Now().Add(20 * time.Millisecond))
		conn, err := w.listens.Accept()
		if err == nil {
			w.t.Cleanup(func() { conn.Close() })
			p := newPeer(w, conn, conn)
			p.hello = p.line()
			if p.hello == nil {
				return nil
			}
			return p
		}
		select {
		case <-gone:
			return nil
		default:
		}
	}
}

// studioStory has a Studio look, act, report, close its pipes and stay. The next one closes.
// It gives the act that was asked and the answer, if there was one.
func studioStory(w *world, gone <-chan struct{}) (asked, answered object) {
	p := w.studioOrGone(gone)
	if p == nil {
		return nil, nil
	}
	a := p.wait(p.ask(object{"op": "look", "session": p.session(), "core": "canvas"}))
	if a == nil {
		return nil, nil
	}
	v := viewOf(w.t, a)
	asked = act("human", v, stroke(1, 1, 2, 2))
	answered = p.wait(p.ask(asked))
	p.reports(v)
	p.raw("!shut")
	if p = w.studioOrGone(gone); p != nil {
		p.wait(p.ask(object{"op": "close"}))
		p.raw("!exit 0")
	}
	return asked, answered
}

// The rows of "What survives", for a supervisor that is killed at each step of a story with a Studio.
func TestWhatSurvivesStudio(t *testing.T) {
	const enough = 90
	reached := make([]bool, enough)
	inShards(t, enough, func(t *testing.T, i int) {
		reached[i] = studioKilledAt(t, i+1)
	})
	n := slices.Index(reached, false)
	if n < 40 || slices.Contains(reached[n:], true) {
		t.Fatalf("the steps that were reached: %v", reached)
	}
	t.Logf("killed at each of %d steps", n)
}

func studioKilledAt(t *testing.T, step int) (killed bool) {
	w := withStudioNotStarted(t, "", "-test-kill", "80ms")
	w.quiet = true
	w.start("-crash-at", fmt.Sprint(step))
	gone := make(chan struct{})
	go func() { io.Copy(io.Discard, w.out); close(gone) }()
	asked, answered := studioStory(w, gone)
	<-gone
	if w.ends() == 0 {
		return false
	}
	l, kept, err := readLog(w.data())
	w.must(err)
	known := l.output // what the log says of each started crossing now
	var open []int
	for _, c := range l.crossings {
		if c.Of == 0 && c.Z == "" && known(c.N) == nil {
			open = append(open, c.N)
		}
	}
	w.start()
	p := w.studio()
	for l.sessions[p.session()] != nil {
		p = w.studio() // that was one of the killed supervisor, which came late
	}
	v := p.looksAt("canvas")
	var again object
	if asked != nil {
		again = p.do(asked)
		if answered != nil && !sameAnswer(again, answered) || again["act"] == nil {
			t.Fatalf("step %d: %v, and then %v", step, answered, again)
		}
		same(t, "it is there once", len(p.looksAt("canvas").Places), 1)
	}
	if v.Base != nil {
		t.Fatal("a new session gets a full look")
	}
	stats := p.stats()["open"].([]any)
	same(t, fmt.Sprintf("step %d: what was open stays open, and this Studio is", step), len(stats), len(open)+1)
	p.do(object{"op": "close"})
	p.raw("!exit 0")
	same(t, "how it ended", w.ends(), 0)
	after := logOf(t, w.data())
	for _, n := range open {
		if after.outputName(n) != "" {
			t.Fatalf("step %d: something came out of crossing %d", step, n)
		}
	}
	w.quiet = false
	w.wrote("killed at a step, opened again", object{"step": step, "asked": asked, "answered": answered},
		object{"entries": l.entries, "torn bytes": len(w.data()) - kept, "open": open, "again": again, "says": w.says()})
	w.verifies()
	return true
}

func sameAnswer(a, b object) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// Killed after terminate is synced, whether it was signalled is unknown.
func TestTerminateInterrupted(t *testing.T) {
	seen := false
	for step := 20; step < 60 && !seen; step++ {
		w := withStudioNotStarted(t, "terminate-interrupted", "-test-kill", "50ms")
		w.start("-crash-at", fmt.Sprint(step))
		gone := make(chan struct{})
		go func() { io.Copy(io.Discard, w.out); close(gone) }()
		studioStory(w, gone)
		<-gone
		w.ends()
		if says := w.says(); len(says) > 0 && says[len(says)-1] == "terminate" {
			seen = true
			v := w.verifies()
			same(t, "open: Studio, and that", len(v.Open), 2)
		}
	}
	if !seen {
		t.Fatal("no step was between the two")
	}
}

// A sync that fails is not followed by anything that would say it had not.
func TestStudioAndAFailedDisk(t *testing.T) {
	w := withStudioNotStarted(t, "")
	w.fail = "sync:3" // the header, the boot and the start of Studio
	w.start()
	p := w.studio()
	if a := p.wait(p.ask(object{"op": "look", "session": p.session(), "core": "canvas"})); a != nil {
		t.Fatalf("it was answered: %v", a)
	}
	same(t, "how it ended", w.ends(), 1)
	if !strings.Contains(w.stderr.String(), "injected") {
		t.Fatal(w.stderr)
	}
}
