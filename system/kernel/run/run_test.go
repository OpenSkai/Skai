package run_test

import (
	"context"
	"errors"
	"reflect"
	"skyra/system/image/act"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
	"strings"
	"testing"
)

type logbook struct {
	records []run.Record
	fail    run.Phase
}

func (l *logbook) Records() ([]run.Record, error) { return l.records, nil }
func (l *logbook) Commit(r run.Record) error {
	if r.Key.Phase == l.fail {
		return errors.New("disk full")
	}
	l.records = append(l.records, r)
	return nil
}

type runtime struct{ calls []run.Execute }

func (rt *runtime) Exec(_ context.Context, x run.Execute) (run.Observation, error) {
	rt.calls = append(rt.calls, x)
	var o run.Observation
	o.Outcome.Value = x.Value
	return o, nil
}
func program(source string) node.Program {
	return node.Program{Revision: "r", Root: "a", Entry: "a", Nodes: map[string]node.Node{"a": {Revision: "1", Image: "a", Directory: ".", Capabilities: []string{"write"}, Bindings: []handles.Binding{{FD: 3, Path: "report", Rights: []string{"write"}}}}}, Images: map[string]node.Image{"a": node.Pin(source)}, Limits: node.Limits{Processes: 5, Frames: 20, Messages: 10, Steps: 100000, Bytes: 100000}}
}
func start(p node.Program) run.Event {
	grants := []string{"write", "read", "list", "create", "notify", "model"}
	return run.Event{Start: &run.Start{ID: "r", Authority: capabilities.Authority{Workspace: "w", Allowed: grants, Human: capabilities.Approval{Workspace: "w", Grants: grants, Program: node.Digest(p)}}}}
}

const write = `def main(v):
    return exec("write",3,"one")
`

func transition(t *testing.T, p node.Program, r run.Run, e run.Event) (run.Run, []run.Effect) {
	t.Helper()
	before := node.Digest(r)
	n, fx, err := run.Step(p, r, e)
	if err != nil {
		t.Fatal(err)
	}
	again, more, err := run.Step(p, r, e)
	if err != nil || !reflect.DeepEqual(again, n) || !reflect.DeepEqual(fx, more) || before != node.Digest(r) {
		t.Fatal("impure step")
	}
	return n, fx
}
func commit(t *testing.T, p node.Program, r run.Run, e run.Event) (run.Run, []run.Effect) {
	t.Helper()
	n, fx := transition(t, p, r, e)
	return transition(t, p, n, run.Event{Response: &run.Response{Key: fx[0].Key}})
}
func TestPhases(t *testing.T) {
	p := program(write)
	r, _ := commit(t, p, run.Run{}, start(p))
	n, fx := transition(t, p, r, run.Event{Tick: true})
	if fx[0].Execute != nil || fx[0].Key.Phase != run.Pending {
		t.Fatal(fx)
	}
	ack := run.Event{Response: &run.Response{Key: fx[0].Key}}
	for _, k := range []run.Key{{Run: "other", Transaction: 2, Phase: run.Pending}, {Run: "r", Transaction: 1, Phase: run.Pending}, {Run: "r", Transaction: 2, Phase: run.Result}} {
		if _, out, e := run.Step(p, n, run.Event{Response: &run.Response{Key: k}}); e == nil || len(out) > 0 {
			t.Fatal("bad ack")
		}
	}
	r, fx = transition(t, p, n, ack)
	if len(fx) != 1 || fx[0].Execute.Path != "report" {
		t.Fatal(fx)
	}
	if _, out, e := run.Step(p, r, ack); e == nil || len(out) > 0 {
		t.Fatal("duplicate ack")
	}
	response := run.Event{Response: &run.Response{Key: fx[0].Key, Observation: &run.Observation{}}}
	n, fx = transition(t, p, r, response)
	if len(n.Runnable) > 0 || n.Frames[1].History.Len() > 0 || fx[0].Key.Phase != run.Result {
		t.Fatal("published early")
	}
	r, _ = transition(t, p, n, run.Event{Response: &run.Response{Key: fx[0].Key}})
	if _, _, e := run.Step(p, r, response); e == nil {
		t.Fatal("duplicate response")
	}
}
func TestRecovery(t *testing.T) {
	for _, phase := range []run.Phase{run.Pending, run.Result} {
		t.Run(string(phase), func(t *testing.T) {
			p := program(write)
			l := &logbook{fail: phase}
			rt := &runtime{}
			s := shell.Shell{Program: p, Journal: l, Runtime: rt}
			e := start(p)
			if err := s.Drive(context.Background(), &e); err == nil {
				t.Fatal("commit succeeded")
			}
			want := 0
			if phase == run.Result {
				want = 1
			}
			if len(rt.calls) != want {
				t.Fatal(rt.calls)
			}
			s = shell.Shell{Program: p, Journal: l, Runtime: rt}
			l.fail = ""
			if err := s.Recover(); err != nil {
				t.Fatal(err)
			}
			if phase == run.Result {
				if err := s.Drive(context.Background(), nil); !errors.Is(err, shell.ErrUnresolved) {
					t.Fatal(err)
				}
				if err := s.Reconcile(2, run.Observation{}); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.Drive(context.Background(), nil); err != nil {
				t.Fatal(err)
			}
			if !s.State.Complete || len(rt.calls) != 1 {
				t.Fatal("write count", rt.calls)
			}
			l.records[1].Intent.Execute.Value = "changed"
			if _, err := run.Replay(p, l.records); err == nil {
				t.Fatal("accepted modified intent")
			}
		})
	}
}

func TestBranches(t *testing.T) {
	p := program(`def main(v):
    start("reader","")
    start("writer","")
    return join()
`)
	for _, id := range []string{"reader", "writer"} {
		op := "read"
		if id == "writer" {
			op = "write"
		}
		p.Nodes[id] = node.Node{Parent: "a", Directory: ".", Image: id, Revision: "1", Capabilities: []string{"read", "write"}, Bindings: []handles.Binding{{FD: 3, Path: "report", Rights: []string{op}}}}
		p.Images[id] = node.Pin(write)
		p.Routes = append(p.Routes, node.Invocation{From: "a", To: id, Mode: "async"})
	}
	r, _ := commit(t, p, run.Run{}, start(p))
	var key run.Key
	for len(r.Runnable) > 0 {
		var fx []run.Effect
		r, fx = commit(t, p, r, run.Event{Tick: true})
		if len(fx) > 0 {
			if key.Run != "" {
				t.Fatal("extra dispatch")
			}
			key = fx[0].Key
		}
	}
	if key.Run == "" || !strings.Contains(r.Frames[2].Result.Error, "fd 3 denies write") || r.Processes[1].Resources["report"].References != 2 {
		t.Fatalf("%+v", r)
	}
	r, _ = commit(t, p, r, run.Event{Response: &run.Response{Key: key, Observation: &run.Observation{}}})
	for !r.Complete {
		r, _ = commit(t, p, r, run.Event{Tick: true})
	}
	if len(r.Processes[1].Resources) != 0 || !strings.Contains(r.Result.Value, "denies write") {
		t.Fatal(r)
	}
}

func TestMessageSpawnAndWait(t *testing.T) {
	p := program(`def main(v):
    spawn("child","")
    send("in","hello")
    return receive("out")
`)
	p.Nodes["child"] = node.Node{Revision: "2", Parent: "a", Image: "child", Directory: "."}
	p.Images["child"] = node.Pin(`def main(v):
    send("out",receive("in"))
    exit("bye")
`)
	p.Routes = []node.Invocation{{From: "a", To: "child", Spawn: true, Mode: "async"}}
	p.Endpoints = map[string]node.Endpoint{"in": {Senders: []string{"a"}, Receivers: []string{"child"}}, "out": {Senders: []string{"child"}, Receivers: []string{"a"}}}
	s := shell.Shell{Program: p, Journal: &logbook{}}
	e := start(p)
	if err := s.Drive(context.Background(), &e); err != nil {
		t.Fatal(err)
	}
	if !s.State.Complete || s.State.Result.Value != "hello" || !s.State.Processes[2].Exited || s.State.Frames[2].Result.Value != "bye" {
		t.Fatal(s.State)
	}
}
func TestAuthority(t *testing.T) {
	p := program(write)
	e := start(p)
	n := p.Nodes["a"]
	n.Bindings[0].Path = "other"
	if _, _, err := run.Step(p, run.Run{}, e); err == nil {
		t.Fatal("accepted changed scope")
	}
	e = start(p)
	e.Start.Authority.Allowed = nil
	if _, _, err := run.Step(p, run.Run{}, e); err == nil {
		t.Fatal("ignored workspace limit")
	}
	im := p.Images["a"]
	im.Interface++
	p.Images["a"] = im
	if _, _, err := run.Step(p, run.Run{}, start(p)); err == nil {
		t.Fatal("accepted interface")
	}
}
func TestAct(t *testing.T) {
	p := program("")
	p.Images["a"] = act.Image()
	for _, create := range []bool{false, true} {
		n := p.Nodes["a"]
		if create {
			n.Capabilities = append(n.Capabilities, "create")
		}
		p.Nodes["a"] = n
		rt := &runtime{}
		s := shell.Shell{Program: p, Journal: &logbook{}, Runtime: rt}
		e := start(p)
		e.Start.Input = `done(tools.write(3, value="authored").stdout)`
		e.Start.Authority.Human.EntryInput = e.Start.Input
		if err := s.Drive(context.Background(), &e); err != nil {
			t.Fatal(err)
		}
		if create != (len(rt.calls) == 1) || create != strings.Contains(s.State.Result.Value, "authored") {
			t.Fatalf("%v %+v", create, s.State.Result)
		}
	}
}

func TestDelayedResponseAndSynchronousGrant(t *testing.T) {
	p := program(`def main(v):
    start("child","one")
    return call("child","two")
`)
	p.Nodes["child"] = node.Node{Parent: "a", Directory: ".", Revision: "1", Image: "child", Capabilities: []string{"read"}, Bindings: []handles.Binding{{FD: 3, Path: "report", Rights: []string{"read"}}}}
	p.Nodes["a"] = node.Node{Directory: ".", Revision: "1", Image: "a"}
	p.Images["child"] = node.Pin(`def main(v):
    return exec("read",3,v)
`)
	p.Routes = []node.Invocation{{From: "a", To: "child", Input: "one", Mode: "async"}, {From: "a", To: "child", Input: "two", Mode: "sync"}}
	r, _ := commit(t, p, run.Run{}, start(p))
	var keys []run.Key
	for len(r.Runnable) > 0 {
		var fx []run.Effect
		r, fx = commit(t, p, r, run.Event{Tick: true})
		if len(fx) > 0 {
			keys = append(keys, fx[0].Key)
		}
	}
	if len(keys) != 2 || r.Frames[1].WaitingFor != 3 || len(r.Frames[1].Descriptors) != 0 {
		t.Fatal(r)
	}
	for _, i := range []int{1, 0} {
		o := run.Observation{}
		o.Outcome.Value = []string{"first", "second"}[i]
		r, _ = commit(t, p, r, run.Event{Response: &run.Response{Key: keys[i], Observation: &o}})
		for len(r.Runnable) > 0 {
			r, _ = commit(t, p, r, run.Event{Tick: true})
		}
		if i == 1 && (r.Complete || !r.Frames[1].Finished) {
			t.Fatal("ancestor lifetime")
		}
	}
	if !r.Complete || r.Result.Value != "second" || len(r.Frames[1].Results) != 2 {
		t.Fatal(r)
	}
}

func TestNoticeReplayAndLimit(t *testing.T) {
	p := program(`def main(v):
    remember("turn", "user")
    label = "dynamic"
    if notify("note", label).ok:
        fail("dynamic status accepted")
    for i in range(20):
        if not notify("note", "literal").ok:
            fail("delivery failed")
    return notify("note","last").reason
`)
	p.Nodes["a"] = node.Node{Directory: ".", Revision: "1", Image: "a", Capabilities: []string{"notify"}}
	r, _ := commit(t, p, run.Run{}, start(p))
	for i := 1; i <= 20; i++ {
		n, fx := commit(t, p, r, run.Event{Tick: true})
		if len(fx) != 1 || fx[0].Deliver.Status.Seq != i {
			t.Fatalf("delivery %d: %+v", i, n.Result)
		}
		r, _ = commit(t, p, n, run.Event{Response: &run.Response{Key: fx[0].Key, Observation: &run.Observation{}}})
	}
	r, _ = commit(t, p, r, run.Event{Tick: true})
	if !r.Complete || r.Result.Value != "turn limit reached" {
		t.Fatal(r.Result)
	}
}

func TestCancelBlockedReceiver(t *testing.T) {
	p := program("def main(v):\n    return receive(\"input\")\n")
	p.Endpoints = map[string]node.Endpoint{"input": {Receivers: []string{"a"}, Host: true}}
	r, _ := commit(t, p, run.Run{}, start(p))
	r, _ = commit(t, p, r, run.Event{Tick: true})
	if len(r.Receivers) != 1 {
		t.Fatal("receiver did not block")
	}
	r, _ = commit(t, p, r, run.Event{Cancel: true})
	if !r.Complete || len(r.Receivers) > 0 || len(r.Processes[1].Resources) > 0 {
		t.Fatal(r)
	}
}
