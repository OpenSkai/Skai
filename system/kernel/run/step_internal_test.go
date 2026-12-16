package run

import (
	"encoding/json"
	"fmt"
	"testing"

	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/node"
)

// history returns a run whose only frame has made n exchanges and is
// runnable, with a machine whose live evaluator is waiting on it.
func history(tb testing.TB, n int) (node.Program, Run, Machine) {
	tb.Helper()
	src := fmt.Sprintf("def main(v):\n    for i in range(%d):\n        exec(\"write\", 3, str(i))\n    return \"done\"\n", n+10)
	p := node.Program{Revision: "r", Root: "a", Entry: "a", Nodes: map[string]node.Node{"a": {Revision: "1", Image: "a", Directory: ".", Capabilities: []string{"write"}, Bindings: []handles.Binding{{FD: 3, Path: "report", Rights: []string{"write"}}}}}, Images: map[string]node.Image{"a": node.Pin(src)}, Limits: node.Limits{Processes: 5, Frames: 20, Messages: 10, Steps: 1 << 30, Bytes: 100000}}
	grants := []string{"write"}
	m := Machine{Cache: NewCache()}
	var r Run
	apply := func(e Event) []Effect {
		n, fx, err := m.Step(p, r, e)
		if err != nil {
			tb.Fatal(err)
		}
		r, fx, err = m.Step(p, n, Event{Response: &Response{Key: fx[0].Key}})
		if err != nil {
			tb.Fatal(err)
		}
		return fx
	}
	apply(Event{Start: &Start{ID: "r", Authority: capabilities.Authority{Workspace: "w", Allowed: grants, Human: capabilities.Approval{Workspace: "w", Grants: grants, Program: node.Digest(p)}}}})
	for r.Frames[1].HistoryLen < n {
		for _, f := range apply(Event{Tick: true}) {
			o := Observation{}
			o.Outcome.Value = f.Execute.Value
			apply(Event{Response: &Response{Key: f.Key, Observation: &o}})
		}
	}
	return p, r, m
}

// cost is what one tick copies and hashes on top of a run.
func cost(tb testing.TB, p node.Program, r Run, m Machine) (hashed, frames, processes int) {
	_, fx, err := m.Step(p, r, Event{Tick: true})
	if err != nil {
		tb.Fatal(err)
	}
	_ = fx
	n := r.next()
	if _, err := n.advance(p, m); err != nil {
		tb.Fatal(err)
	}
	b, err := json.Marshal(struct {
		Event  Event
		Change any
	}{Event{Tick: true}, n.change()})
	if err != nil {
		tb.Fatal(err)
	}
	return len(b), len(n.frames), len(n.processes)
}

func TestLinearStepCost(t *testing.T) {
	var base int
	for _, n := range []int{10, 100, 1000} {
		p, r, m := history(t, n)
		hashed, frames, procs := cost(t, p, r, m)
		t.Logf("exchanges=%d: hashed %d bytes per step, copied %d frames and %d processes", n, hashed, frames, procs)
		if base == 0 {
			base = hashed
		}
		// Only the digits of the history length and position may grow.
		if hashed > base+16 || frames != 1 || procs != 0 {
			t.Fatalf("step cost grew with history: %d bytes (base %d), %d frames", hashed, base, frames)
		}
		m.Cache.Close()
	}
}

func BenchmarkStep(b *testing.B) {
	for _, n := range []int{10, 100, 1000} {
		b.Run(fmt.Sprintf("exchanges=%d", n), func(b *testing.B) {
			p, r, m := history(b, n)
			defer m.Cache.Close()
			hashed, _, _ := cost(b, p, r, m)
			b.ReportMetric(float64(hashed), "hashed-B/op")
			b.ResetTimer()
			for b.Loop() {
				if _, _, err := m.Step(p, r, Event{Tick: true}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
