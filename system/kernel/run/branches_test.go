package run_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"skyra/system/kernel/handles"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
	"skyra/system/runtime/executables"
)

type handler func(context.Context, run.Execute) (run.Observation, error)

func (h handler) Exec(ctx context.Context, x run.Execute) (run.Observation, error) { return h(ctx, x) }

func TestConcurrentCapsAndTargetedJoin(t *testing.T) {
	p := program(`def main(v):
    a = start("worker","A")
    b = start("worker","B")
    c = start("worker","C")
    return join(c)+join(b)+join(a)
`)
	p.Nodes["worker"] = node.Node{Parent: "a", Directory: ".", Revision: "1", Image: "w", Capabilities: []string{"model"}}
	p.Images["w"] = node.Pin("def main(v):\n    return exec(\"model\", value=v)")
	p.Routes = []node.Invocation{{From: "a", To: "worker", Mode: "both", AnyInput: true}}
	e := start(p)
	e.Start.Authority.Caps = &node.Caps{Model: 2}
	l := &logbook{}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	gate := make(chan struct{})
	var active, peak atomic.Int32
	s := shell.Shell{Program: p, Journal: l, Runtime: handler(func(ctx context.Context, x run.Execute) (o run.Observation, err error) {
		n := active.Add(1)
		defer active.Add(-1)
		for old := peak.Load(); old < n; old = peak.Load() {
			if peak.CompareAndSwap(old, n) {
				break
			}
		}
		if x.Value == "A" {
			select {
			case <-gate:
			case <-ctx.Done():
				return o, ctx.Err()
			}
		}
		if x.Value == "C" {
			close(gate)
		}
		o.Outcome.Value = x.Value
		return
	})}
	if err := s.Drive(ctx, &e); err != nil || s.State.Result.Value != "CBA" || peak.Load() != 2 {
		t.Fatal(err, peak.Load(), s.State.Result)
	}
	r, err := run.Replay(p, l.records)
	if err != nil || r.Digest != s.State.Digest {
		t.Fatal(err)
	}
}
func TestRegionLoan(t *testing.T) {
	for _, tc := range []struct{ body, want string }{

		{`exec("write",3,"oops",path="a")`, "write region lent"},
		{`open(3,"a",["write"])`, "overlapping write region"},
		{`call("w","")`, "route mode denied"},
	} {
		p := directory("def main(v):\n    start(\"w\",\"\")\n    "+tc.body+"\n", "write")
		p.Nodes["w"] = node.Node{Revision: "1", Directory: ".", Parent: "a", Image: "child", Capabilities: []string{"write"}, Bindings: []handles.Binding{{FD: 3, Path: "src/a", Rights: []string{"write"}}}}
		p.Images["child"] = node.Pin("def main(v):\n    return receive(\"q\")")
		p.Endpoints = map[string]node.Endpoint{"q": {Receivers: []string{"w"}}}
		p.Routes = []node.Invocation{{From: "a", To: "w", Mode: "async"}}
		e := start(p)
		s := shell.Shell{Program: p, Journal: &logbook{}}
		if err := s.Drive(context.Background(), &e); err != nil || !strings.Contains(s.State.Frames[1].Result.Error, tc.want) {
			t.Fatal(err, s.State.Frames[1].Result)
		}
	}
}
func TestStaleAndDescriptorReplay(t *testing.T) {
	p := directory(`def main(v):
    exec("model",value=state())
    fd=open(3,"a",["read"])
    evaluate("tools.read(4)")
    join(start("w",""))
    exec("model",value="first")
    return exec("model",value="second")
`, "read", "write")
	n := p.Nodes["a"]
	n.Capabilities = append(n.Capabilities, "model")
	p.Nodes["a"] = n
	p.Nodes["w"] = node.Node{Revision: "1", Directory: ".", Parent: "a", Image: "child", Capabilities: []string{"write"}, Bindings: []handles.Binding{{FD: 3, Path: "src/a", Rights: []string{"write"}}}}
	p.Images["child"] = node.Pin(write)
	p.Routes = []node.Invocation{{From: "a", To: "w", Mode: "async"}}
	e := start(p)
	rt := &runtime{}
	l := &logbook{}
	s := shell.Shell{Machine: run.Machine{Cache: run.NewCache()}, Program: p, Journal: l, Runtime: rt}
	defer s.Machine.Cache.Close()
	if err := s.Drive(context.Background(), &e); err != nil || len(rt.calls) != 5 || !strings.Contains(rt.calls[3].Value, "$2 is stale: src/a") || rt.calls[4].Value != "second" {
		t.Fatal(err, s.State.Result, rt.calls)
	}
	r, err := run.Replay(p, l.records)
	if err != nil || r.Digest != s.State.Digest {
		t.Fatal(err)
	}
}

func TestWitnessRecovery(t *testing.T) {
	for _, test := range []string{"before", "after", "keep", "retry", "abandon"} {
		t.Run(test, func(t *testing.T) {
			dir := t.TempDir()
			root, err := os.Open(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			rt := &executables.Runtime{Root: root, MaxBytes: 1024}
			p := program(write)
			e := start(p)
			l := &logbook{}
			s := shell.Shell{Program: p, Runtime: rt, Journal: l}
			if err = s.Drive(context.Background(), &e); err != nil {
				t.Fatal(err)
			}
			if len(l.records) < 5 || !l.records[1].Intent.Execute.Probe || l.records[3].Intent.Execute.Expected == nil {
				t.Fatal("missing durable expectation")
			}
			l.records = l.records[:4]
			path := filepath.Join(dir, "report")
			if test != "after" {
				if err = os.Remove(path); err != nil {
					t.Fatal(err)
				}
			}
			if test != "after" && test != "before" {
				if err = os.WriteFile(path, []byte("external"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			s = shell.Shell{Runtime: rt, Journal: l}
			if err = s.Recover(); err != nil {
				t.Fatal(err)
			}
			err = s.Drive(context.Background(), nil)
			if test != "after" && test != "before" {
				if !errors.Is(err, shell.ErrUnresolved) || s.Cards[4].Current != node.Hash("external") {
					t.Fatal(err, s.Cards)
				}
				if test == "retry" {
					if err = os.Remove(path); err != nil {
						t.Fatal(err)
					}
				}
				if err = s.Decide(4, run.Decision(test)); err != nil {
					t.Fatal(err)
				}
				err = s.Drive(context.Background(), nil)
			}
			if err != nil || !s.State.Complete {
				t.Fatal(err)
			}
			b, err := os.ReadFile(path)
			want := "one"
			if test == "keep" || test == "abandon" {
				want = "external"
			}
			if err != nil || string(b) != want {
				t.Fatal(err, string(b))
			}
			r, err := run.Replay(p, l.records)
			if err != nil || r.Digest != s.State.Digest {
				t.Fatal(err)
			}
		})
	}
}

func TestCommittedReadSuppliesProof(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "report"), []byte("before"), 0600); err != nil {
		t.Fatal(err)
	}
	root, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	p := program(`def main(v):
    exec("read",3)
    return exec("edit",3,'{"Old":"before","New":"after"}')`)
	n := p.Nodes["a"]
	n.Capabilities = []string{"read", "edit"}
	n.Bindings[0].Rights = n.Capabilities
	p.Nodes["a"] = n
	e := start(p)
	e.Start.Authority.Allowed = n.Capabilities
	e.Start.Authority.Human.Grants = n.Capabilities
	l := &logbook{}
	s := shell.Shell{Program: p, Journal: l, Runtime: &executables.Runtime{Root: root, MaxBytes: 1024}}
	if err = s.Drive(context.Background(), &e); err != nil || s.State.Result.Error != "" {
		t.Fatal(err, s.State.Result)
	}
	x := l.records[3].Intent.Execute
	if x.Probe || x.Expected == nil || x.Expected.Before != node.Hash("before") || x.Expected.After != node.Hash("after") {
		t.Fatal(x)
	}
	if _, err = run.Replay(p, l.records); err != nil {
		t.Fatal(err)
	}
}

// The first worker lost its outcome and the next one is queued behind
// the exec cap. Recovery must keep the first region until a human decides,
// while freeing the slot for the unrelated second operation.
func TestRecoveryFreesSlotForSibling(t *testing.T) {
	p := program(`def main(v):
    start("a1","")
    start("a2","")
    return join()`)
	p.Caps = &node.Caps{Exec: 1}
	// plan.save is an exec-kind write whose outcome no witness can prove.
	p.Images["child"] = node.Pin(`def main(v):
    return exec("plan.save",3,v)`)
	rights := []string{"read", "list", "write", "edit", "mkdir"}
	for _, name := range []string{"a1", "a2"} {
		p.Nodes[name] = node.Node{Parent: "a", Image: "child", Directory: ".", Revision: "1", Capabilities: rights, Bindings: []handles.Binding{{FD: 3, Path: name, Rights: rights}}}
		p.Routes = append(p.Routes, node.Invocation{From: "a", To: name, Mode: "async"})
	}
	l := &logbook{}
	var r run.Run
	first := start(p)
	first.Start.Authority.Allowed = append(first.Start.Authority.Allowed, "edit", "mkdir")
	first.Start.Authority.Human.Grants = first.Start.Authority.Allowed
	for event := first; ; event = (run.Event{Tick: true}) {
		proposed, fx := transition(t, p, r, event)
		l.records = append(l.records, *fx[0].Commit)
		r, _ = transition(t, p, proposed, run.Event{Response: &run.Response{Key: fx[0].Key}})
		if len(r.Runnable) == 0 {
			break
		}
	}
	rt := &runtime{}
	s := shell.Shell{Runtime: rt, Journal: l}
	if err := s.Recover(); err != nil {
		t.Fatal(err)
	}
	if err := s.Drive(context.Background(), nil); !errors.Is(err, shell.ErrUnresolved) || len(s.Cards) != 1 || len(rt.calls) != 1 || rt.calls[0].Path != "a2" {
		t.Fatal(err, s.Cards, rt.calls)
	}
	if s.State.Frames[2].Descriptors[3].Path != "a1" || !s.State.Frames[3].Finished {
		t.Fatal("wrong region lifetime")
	}
	for tx := range s.Cards {
		if err := s.Decide(tx, run.Abandon); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Drive(context.Background(), nil); err != nil || !s.State.Complete {
		t.Fatal(err)
	}
	if _, err := run.Replay(p, l.records); err != nil {
		t.Fatal(err)
	}
}

func TestStartRefusalAllowsJoinAndRetry(t *testing.T) {
	p := program(`def main(v):
    first = start("w","")
    refused = start("w","")
    if "overlapping write region" not in refused.error:
        fail(refused.error)
    send("q","first")
    a = join(first)
    second = start("w","")
    send("q","second")
    return a + join(second)`)
	p.Nodes["w"] = node.Node{Parent: "a", Directory: ".", Revision: "1", Image: "child", Capabilities: []string{"write"}, Bindings: []handles.Binding{{FD: 3, Path: "report", Rights: []string{"write"}}}}
	p.Images["child"] = node.Pin("def main(v):\n    return receive(\"q\")")
	p.Endpoints = map[string]node.Endpoint{"q": {Senders: []string{"a"}, Receivers: []string{"w"}}}
	p.Routes = []node.Invocation{{From: "a", To: "w", Mode: "async"}}
	e := start(p)
	l := &logbook{}
	s := shell.Shell{Program: p, Journal: l}
	if err := s.Drive(context.Background(), &e); err != nil || s.State.Result.Value != "firstsecond" || len(s.State.Frames) != 3 {
		t.Fatal(err, s.State.Result)
	}
	if r, err := run.Replay(p, l.records); err != nil || r.Digest != s.State.Digest {
		t.Fatal(err)
	}
}
