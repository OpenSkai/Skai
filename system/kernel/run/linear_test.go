package run_test

import (
	"fmt"
	"strings"
	"testing"

	"skyra/system/kernel/node"
	"skyra/system/kernel/process"
	"skyra/system/kernel/run"
)

// loop makes n write requests, then calls a helper that makes two more.
func loop(n int) string {
	return fmt.Sprintf(`def more(x):
    exec("write", 3, x + "a")
    return exec("write", 3, x + "b")

def main(v):
    acc = ""
    for i in range(%d):
        acc = exec("write", 3, str(i))
    return more(acc)
`, n)
}

// script drives a run step by step. respond answers each Execute; cancel
// injects a host cancellation after that many ticks (0 never).
type script struct {
	m       run.Machine
	p       node.Program
	r       run.Run
	records []run.Record
	respond func(run.Execute) string
}

func (s *script) apply(t *testing.T, e run.Event) []run.Effect {
	t.Helper()
	n, fx, err := s.m.Step(s.p, s.r, e)
	if err != nil {
		t.Fatal(err)
	}
	s.records = append(s.records, *fx[0].Commit)
	r, d, err := s.m.Step(s.p, n, run.Event{Response: &run.Response{Key: fx[0].Key}})
	if err != nil {
		t.Fatal(err)
	}
	s.r = r
	return d
}

func (s *script) ticks(t *testing.T, limit, cancel int) {
	t.Helper()
	for i := 1; !s.r.Complete && len(s.r.Runnable) > 0 && (limit == 0 || i <= limit); i++ {
		if i == cancel {
			s.apply(t, run.Event{Cancel: true})
			return
		}
		for _, f := range s.apply(t, run.Event{Tick: true}) {
			var o run.Observation
			o.Outcome.Value = s.respond(*f.Execute)
			s.apply(t, run.Event{Response: &run.Response{Key: f.Key, Observation: &o}})
		}
	}
}

func echo(x run.Execute) string  { return x.Value }
func other(x run.Execute) string { return "other " + x.Value }

func newScript(m run.Machine, p node.Program, respond func(run.Execute) string) *script {
	return &script{m: m, p: p, respond: respond}
}

func run1(t *testing.T, m run.Machine, p node.Program, respond func(run.Execute) string, cancel int) *script {
	t.Helper()
	s := newScript(m, p, respond)
	s.apply(t, start(p))
	s.ticks(t, 0, cancel)
	return s
}

func same(t *testing.T, name string, a, b *script) {
	t.Helper()
	if len(a.records) != len(b.records) {
		t.Fatalf("%s: %d records, want %d", name, len(b.records), len(a.records))
	}
	for i := range a.records {
		if a.records[i].StateDigest != b.records[i].StateDigest || node.Digest(a.records[i]) != node.Digest(b.records[i]) {
			t.Fatalf("%s: record %d differs", name, i)
		}
	}
	if node.Digest(a.r) != node.Digest(b.r) {
		t.Fatalf("%s: final state differs", name)
	}
	for id, f := range a.r.Frames {
		if node.Digest(f.History.All()) != node.Digest(b.r.Frames[id].History.All()) {
			t.Fatalf("%s: frame %d history differs", name, id)
		}
	}
}

func TestCacheEquivalence(t *testing.T) {
	p := program(loop(12))
	off := run1(t, run.Machine{}, p, echo, 0)
	if !off.r.Complete || off.r.Result.Value != "11b" {
		t.Fatalf("%+v", off.r.Result)
	}
	cache := run.NewCache()
	on := run1(t, run.Machine{Cache: cache}, p, echo, 0)
	same(t, "complete", off, on)
	if cache.Starts != 1 || cache.Live() != 0 {
		t.Fatalf("starts %d live %d", cache.Starts, cache.Live())
	}

	// Cancellation partway stops the live evaluator.
	offCancel := run1(t, run.Machine{}, p, echo, 5)
	onCancel := run1(t, run.Machine{Cache: cache}, p, echo, 5)
	same(t, "cancel", offCancel, onCancel)
	if !onCancel.r.Complete || cache.Live() != 0 {
		t.Fatal("cancelled evaluator kept")
	}

	// Mismatch: a live evaluator from an abandoned run with the same ID and a
	// different history is replaced, not continued.
	abandoned := newScript(run.Machine{Cache: cache}, p, echo)
	abandoned.apply(t, start(p))
	abandoned.ticks(t, 4, 0)
	if cache.Live() != 1 {
		t.Fatal("expected a live evaluator")
	}
	starts := cache.Starts
	offOther := run1(t, run.Machine{}, p, other, 0)
	onOther := run1(t, run.Machine{Cache: cache}, p, other, 0)
	same(t, "mismatch", offOther, onOther)
	if cache.Starts != starts+1 {
		t.Fatalf("mismatched evaluator not rebuilt: %d starts", cache.Starts-starts)
	}

	// Recovery partway: replay the journal into a fresh cache and continue.
	half := newScript(run.Machine{Cache: run.NewCache()}, p, echo)
	half.apply(t, start(p))
	half.ticks(t, 6, 0)
	recovered := run.Machine{Cache: run.NewCache()}
	r, err := run.Machine{}.Replay(p, half.records)
	if err != nil {
		t.Fatal(err)
	}
	cont := &script{m: recovered, p: p, r: r, records: append([]run.Record(nil), half.records...), respond: echo}
	cont.ticks(t, 0, 0)
	same(t, "recovery", off, cont)
}

type counting struct {
	evs []*process.Conduit
}

func (c *counting) Start(source, dir string, f process.Frame, steps int) (process.Evaluator, error) {
	ev, err := process.Start(source, dir, f, steps)
	if err == nil {
		c.evs = append(c.evs, ev.(*process.Conduit))
	}
	return ev, err
}
func (c *counting) steps() uint64 {
	var total uint64
	for _, ev := range c.evs {
		total += ev.Steps()
	}
	return total
}

func TestLinearLiveCost(t *testing.T) {
	var lines []string
	var perRequest []float64
	for _, n := range []int{10, 100, 1000} {
		p := program(loop(n))
		live := &counting{}
		cache := run.NewCache()
		s := run1(t, run.Machine{Interpreter: live, Cache: cache}, p, echo, 0)
		if want := fmt.Sprintf("%db", n-1); s.r.Result.Value != want {
			t.Fatalf("N=%d: %+v", n, s.r.Result)
		}
		if len(live.evs) != 1 || cache.Starts != 1 {
			t.Fatalf("N=%d: %d evaluator starts", n, len(live.evs))
		}
		line := fmt.Sprintf("N=%d live: starts=%d steps=%d", n, len(live.evs), live.steps())
		perRequest = append(perRequest, float64(live.steps())/float64(n))
		if n <= 100 || !testing.Short() {
			replay := &counting{}
			run1(t, run.Machine{Interpreter: replay}, p, echo, 0)
			line += fmt.Sprintf(" | rebuild each step: starts=%d steps=%d", len(replay.evs), replay.steps())
		}
		lines = append(lines, line)
	}
	for _, l := range lines {
		t.Log(l)
	}
	// Steps per request stay flat: within 2x from N=10 to N=1000.
	if perRequest[2] > 2*perRequest[0] {
		t.Fatalf("live steps per request grew: %v", perRequest)
	}
}

func TestRecoveryRebuildsOnce(t *testing.T) {
	p := program(loop(20))
	half := newScript(run.Machine{Cache: run.NewCache()}, p, echo)
	half.apply(t, start(p))
	half.ticks(t, 8, 0)
	// The recovering shell replays without evaluators of its own, as the
	// system command does, then continues with a fresh cache.
	r, err := run.Machine{}.Replay(p, half.records)
	if err != nil {
		t.Fatal(err)
	}
	live := &counting{}
	cache := run.NewCache()
	cont := &script{m: run.Machine{Interpreter: live, Cache: cache}, p: p, r: r, respond: echo}
	cont.ticks(t, 1, 0)
	if cache.Starts != 1 || cache.Continues != 0 {
		t.Fatalf("first step: starts %d continues %d", cache.Starts, cache.Continues)
	}
	cont.ticks(t, 0, 0)
	if !cont.r.Complete || cache.Starts != 1 || cache.Continues == 0 || cont.r.Result.Value != "19b" {
		t.Fatalf("starts %d continues %d complete %v", cache.Starts, cache.Continues, cont.r.Complete)
	}
	// Replaying into a cached machine runs each frame live from the start.
	replayCache := run.NewCache()
	if _, err := (run.Machine{Cache: replayCache}).Replay(p, half.records); err != nil {
		t.Fatal(err)
	}
	if replayCache.Starts != 1 {
		t.Fatalf("replay started %d evaluators", replayCache.Starts)
	}
	replayCache.Close()
}

func TestTamperDetection(t *testing.T) {
	p := program(loop(6))
	s := run1(t, run.Machine{}, p, echo, 0)
	if _, err := run.Replay(p, s.records); err != nil {
		t.Fatal(err)
	}
	for i, rec := range s.records {
		if rec.Event.Response == nil || rec.Event.Response.Observation == nil {
			continue
		}
		// An earlier history exchange: change one observed outcome.
		altered := append([]run.Record(nil), s.records...)
		o := *rec.Event.Response.Observation
		o.Outcome.Value += "!"
		resp := *rec.Event.Response
		resp.Observation = &o
		altered[i].Event.Response = &resp
		_, err := run.Replay(p, altered)
		if err == nil || !strings.Contains(err.Error(), fmt.Sprintf("record %d:", i)) {
			t.Fatalf("altered exchange %d: %v", i, err)
		}
	}
	for i := range s.records {
		altered := append([]run.Record(nil), s.records...)
		altered[i].StateDigest = strings.Repeat("0", 64)
		if _, err := run.Replay(p, altered); err == nil || !strings.Contains(err.Error(), fmt.Sprintf("record %d:", i)) {
			t.Fatalf("altered digest %d: %v", i, err)
		}
	}
	// The chain covers what came before: the same event on a different
	// history yields a different digest.
	a := run1(t, run.Machine{}, p, echo, 0)
	b := run1(t, run.Machine{}, p, other, 0)
	if a.records[len(a.records)-1].StateDigest == b.records[len(b.records)-1].StateDigest {
		t.Fatal("chain ignores history")
	}
}
