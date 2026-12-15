package boot_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"skyra/system/host/boot"
	"skyra/system/host/supervisor"
	"skyra/system/image/think"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
)

type adapter struct {
	calls   []run.Execute
	updates []run.Deliver
}

func (a *adapter) Exec(_ context.Context, x run.Execute) (run.Observation, error) {
	a.calls = append(a.calls, x)
	var o run.Observation
	o.Session = run.Session{ID: "session"}
	o.Outcome.Value = `{"message":"received"}`
	if len(a.calls) == 1 {
		o.Outcome.Value = `{"program":"notify(\"reading\",\"private status\")\nresult = tools.read(3)\ndone(result.stdout)"}`
	}
	return o, nil
}
func (a *adapter) Deliver(_ context.Context, x run.Deliver) error {
	a.updates = append(a.updates, x)
	return nil
}
func TestStudioRestart(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "report"), []byte("evidence"), 0600); err != nil {
		t.Fatal(err)
	}
	grants := []string{"read", "model", "notify", "reply"}
	p := node.Program{Root: "think", Entry: "think", Revision: "1", Nodes: map[string]node.Node{"think": {Image: "think", Directory: ".", Revision: "1", Capabilities: grants, Bindings: []handles.Binding{{FD: 3, Path: "report", Rights: []string{"read"}}}}}, Images: map[string]node.Image{"think": think.Conversation()}, Endpoints: map[string]node.Endpoint{"user": {Host: true, Receivers: []string{"think"}}}, Limits: node.Limits{Processes: 1, Frames: 1, Messages: 5, Steps: 100000, Bytes: 100000}}
	a := &adapter{}
	c := boot.Config{Workspace: dir, Log: filepath.Join(t.TempDir(), "test.system"), Authority: capabilities.Authority{Workspace: dir, Allowed: grants, Human: capabilities.Approval{Program: node.Digest(p), Workspace: dir, EntryInput: "hello", Grants: grants}}, Provider: a, Host: a}
	open := func() (*boot.Worker, error) { return boot.Open(p, c) }
	w, err := open()
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err = w.Start(ctx, "run", "hello"); err != nil {
		t.Fatal(err)
	}
	if len(a.calls) != 2 || len(a.updates) != 2 || a.updates[0].Status.Text != "private status" || a.updates[1].Reply != "received" || !strings.Contains(a.calls[1].Value, "evidence") || strings.Contains(a.calls[1].Value, "private status") {
		t.Fatalf("%+v %+v %+v", w.State.Result, a.calls, a.updates)
	}
	if err = os.Remove(filepath.Join(dir, "report")); err != nil {
		t.Fatal(err)
	}
	p = node.Program{} // restart solely from journal snapshot
	sup := supervisor.Supervisor{Current: w, Open: open}
	if err = sup.Replace(func() (*boot.Worker, error) { return nil, errors.New("bad worker") }); err == nil || sup.Current == nil {
		t.Fatal(err)
	}
	w = sup.Current
	defer w.Close()
	if len(a.calls) != 2 || len(a.updates) != 2 {
		t.Fatal("replay dispatched live work")
	}
	if err = w.Send(ctx, "user", "wake: approved"); err != nil {
		t.Fatal(err)
	}
	if len(a.calls) != 3 || a.calls[2].Conversation.Session.ID != "session" || strings.Contains(a.calls[2].Value, "evidence") || !strings.Contains(a.calls[2].Value, "wake: approved") || a.calls[2].System != a.calls[0].System {
		t.Fatal(a.calls)
	}
	if err = w.Send(ctx, "user", ""); err != nil || !w.State.Complete {
		t.Fatal(err, w.State)
	}
}
