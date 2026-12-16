package run_test

import (
	"context"
	"encoding/json"
	"os"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
	"skyra/system/runtime/executables/plan"
	"skyra/system/runtime/project"
	native "skyra/system/runtime/reconstruction/native"
	"skyra/system/runtime/steps"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func planned(op string) (node.Program, run.Event) {
	name := "plan." + op
	need, _ := capabilities.Lookup(name)
	p := program("def main(v):\n    return exec(\"" + name + "\",3,v)")
	grants := append(append([]string{}, need.Rights...), need.Capabilities...)
	p.Nodes["a"] = node.Node{Directory: ".", Image: "a", Revision: "1", Capabilities: grants, Bindings: []handles.Binding{{FD: 3, Path: ".", Rights: need.Rights}}}
	e := start(p)
	e.Start.Authority.Allowed = grants
	e.Start.Authority.Human.Grants = grants
	return p, e
}

func TestCompositeReconstruction(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for path, text := range map[string]string{"go.mod": "module demo\ngo 1.25\n", "count.go": "package demo\n// count returns the byte count.\nfunc count(s string) int {return len(s)}\n"} {
		if err = root.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := project.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err = project.Save(root, snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var q native.Request
	for id, n := range snapshot.Project.Nodes {
		if n.Name == "count" {
			q = native.Request{TreeID: snapshot.Project.ID, Node: id, Revision: n.Revision}
		}
	}
	calls := 0
	for _, op := range []string{"reconstruct", "verify", "apply"} {
		p, e := planned(op)
		raw, _ := json.Marshal(q)
		e.Start.Input = string(raw)
		e.Start.Authority.Human.EntryInput = string(raw)
		l := &logbook{}
		rt := plan.Service{Directory: root.Name(), Operation: op, Ask: func(string, string) (string, error) {
			calls++
			return "func count(s string) int { n := len(s); return n }", nil
		}}
		s := shell.Shell{Program: p, Journal: l, Runtime: rt}
		if err = s.Drive(context.Background(), &e); err != nil || s.State.Result.Error != "" {
			t.Fatal(op, err, s.State.Result.Error)
		}
		var report native.Report
		if err = json.Unmarshal([]byte(s.State.Result.Value), &report); err != nil {
			t.Fatal(err)
		}
		q.Candidate = report.Candidate
		q.Verified = report.Verified
		var names []string
		for _, rec := range l.records {
			if rec.Intent != nil {
				names = append(names, rec.Intent.Execute.Pipeline.Next.Name)
			}
		}
		t.Log(op, names)
		// Restore from the last durable intent, with the file already published.
		// An applied revision must still reach evidence without editing twice.
		for i, rec := range l.records {
			if rec.Intent == nil || rec.Intent.Execute.Expected == nil {
				continue
			}
			interrupted := &logbook{records: append([]run.Record{}, l.records[:i+1]...)}
			recovered := shell.Shell{Journal: interrupted, Runtime: rt}
			if err := recovered.Recover(); err != nil {
				t.Fatal(err)
			}
			if err := recovered.Drive(context.Background(), nil); err != nil || recovered.State.Result != s.State.Result {
				t.Fatal(op, rec.Intent.Execute.Pipeline.Next.Name, err, recovered.State.Result.Error)
			}
			if interrupted.records[i+1].Event.Response.Source != run.Witnessed {
				t.Fatal("missing witness")
			}
			if _, err := run.Replay(p, interrupted.records); err != nil {
				t.Fatal(err)
			}
		}
		if names[len(names)-1] != "record" || op == "verify" && (q.Verified == "" || len(names) < 6) {
			t.Fatal(op, names, report)
		}
		if r, err := run.Replay(p, l.records); err != nil || r.Digest != s.State.Digest {
			t.Fatal(err)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
	data, _ := root.ReadFile("count.go")
	if !strings.Contains(string(data), "n := len") {
		t.Fatal(string(data))
	}
}

func TestInterruptedComposite(t *testing.T) {
	p, e := planned("reconstruct")
	l := &logbook{}
	var calls []string
	rt := handler(func(ctx context.Context, x run.Execute) (run.Observation, error) {
		return steps.Run(ctx, x, func(ctx context.Context, x run.Execute) (o run.Observation, err error) {
			for _, role := range []string{"writer", "challenger", "judge"} {
				o.Outcome.Value, err = steps.Do(ctx, role, "model", "", o.Outcome.Value, func() (string, error) { calls = append(calls, role); return role, nil })
			}
			return
		})
	})
	s := shell.Shell{Program: p, Journal: l, Runtime: rt}
	if err := s.Drive(context.Background(), &e); err != nil {
		t.Fatal(err)
	}
	for i, rec := range l.records {
		if rec.Intent != nil && rec.Intent.Execute.Pipeline.Next.Name == "judge" {
			l.records = l.records[:i+1]
			break
		}
	}
	s = shell.Shell{Journal: l, Runtime: rt}
	if err := s.Recover(); err != nil {
		t.Fatal(err)
	}
	if err := s.Drive(context.Background(), nil); err != nil || s.State.Result.Value != "judge" || strings.Join(calls, ",") != "writer,challenger,judge,judge" {
		t.Fatal(err, calls, s.State.Result)
	}
}

func TestCompositeModelCap(t *testing.T) {
	p := program(`def main(v):
    start("w","1")
    start("w","2")
    start("w","3")
    start("w","4")
    start("w","5")
    return join()`)
	worker, _ := planned("reconstruct")
	n := worker.Nodes["a"]
	n.Parent = "a"
	n.Image = "w"
	p.Images["w"] = worker.Images["a"]
	p.Nodes["w"] = n
	p.Routes = []node.Invocation{{From: "a", To: "w", Mode: "async", AnyInput: true}}
	p.Caps = &node.Caps{Model: 2}
	e := start(p)
	e.Start.Authority.Allowed = append(e.Start.Authority.Allowed, capabilities.PublishEvidence)
	e.Start.Authority.Human.Grants = e.Start.Authority.Allowed
	e.Start.Authority.Caps = &node.Caps{Model: 10}
	l := &logbook{}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var active, total, peak atomic.Int32
	gate := make(chan struct{})
	rt := handler(func(ctx context.Context, x run.Execute) (run.Observation, error) {
		return steps.Run(ctx, x, func(ctx context.Context, x run.Execute) (o run.Observation, err error) {
			o.Outcome.Value, err = steps.Do(ctx, "writer", "model", "", x.Value, func() (string, error) {
				n := active.Add(1)
				defer active.Add(-1)
				for old := peak.Load(); n > old; old = peak.Load() {
					if peak.CompareAndSwap(old, n) {
						break
					}
				}
				if total.Add(1) == 2 {
					close(gate)
				}
				select {
				case <-gate:
					return x.Value, nil
				case <-ctx.Done():
					return "", ctx.Err()
				}
			})
			return
		})
	})
	s := shell.Shell{Program: p, Runtime: rt, Journal: l}
	if err := s.Drive(ctx, &e); err != nil || peak.Load() != 2 || total.Load() != 5 || !s.State.Complete {
		t.Fatal(err, peak.Load(), total.Load(), s.State.Result)
	}
}

func TestEvidenceRegionConflict(t *testing.T) {
	p, e := planned("reconstruct")
	p.Images["a"] = node.Pin(`def main(v):
    start("lock","")
    return exec("plan.reconstruct",3,v)`)
	p.Images["lock"] = node.Pin(`def main(v):
    return receive("never")`)
	p.Nodes["lock"] = node.Node{Parent: "a", Image: "lock", Directory: ".", Revision: "1", Capabilities: []string{"write"}, Bindings: []handles.Binding{{FD: 3, Path: ".skyra/conversion", Rights: []string{"write"}}}}
	p.Endpoints = map[string]node.Endpoint{"never": {Receivers: []string{"lock"}}}
	p.Routes = []node.Invocation{{From: "a", To: "lock", Mode: "async"}}
	e = start(p)
	e.Start.Authority.Allowed = append(e.Start.Authority.Allowed, capabilities.PublishEvidence)
	e.Start.Authority.Human.Grants = e.Start.Authority.Allowed
	rt := handler(func(ctx context.Context, x run.Execute) (run.Observation, error) {
		return steps.Run(ctx, x, func(ctx context.Context, x run.Execute) (run.Observation, error) {
			return run.Observation{}, steps.Publish(ctx, "record", "", ".skyra/conversion/file.json", []byte("{}"), func() error { panic("publication should be denied") })
		})
	})
	s := shell.Shell{Program: p, Journal: &logbook{}, Runtime: rt}
	if err := s.Drive(context.Background(), &e); err != nil || !strings.Contains(s.State.Frames[1].Result.Error, "overlapping write region") {
		t.Fatal(err, s.State.Frames[1].Result)
	}
}

func TestPublicationRequiresDelegatedGrant(t *testing.T) {
	for _, tc := range []struct{ op, grant string }{
		{"reconstruct", capabilities.PublishEvidence},
		{"build", capabilities.PublishRuntime},
		{"verify", capabilities.PublishEvidence},
		{"apply", capabilities.PublishEvidence},
	} {
		t.Run(tc.op, func(t *testing.T) {
			p, _ := planned(tc.op)
			n := p.Nodes["a"]
			n.Capabilities = slices.DeleteFunc(n.Capabilities, func(c string) bool { return c == tc.grant })
			p.Nodes["a"] = n
			e := start(p)
			e.Start.Authority.Allowed = append(slices.Clone(n.Capabilities), tc.grant)
			e.Start.Authority.Human.Grants = e.Start.Authority.Allowed
			rt := &runtime{}
			s := shell.Shell{Program: p, Journal: &logbook{}, Runtime: rt}
			if err := s.Drive(context.Background(), &e); err != nil || !strings.Contains(s.State.Result.Error, tc.grant) || len(rt.calls) != 0 || len(s.State.Frames) != 1 {
				t.Fatal(err, s.State.Result, rt.calls)
			}
		})
	}
}

func TestChallengeCannotPublishEvidence(t *testing.T) {
	p, e := planned("reconstruct")
	p.Images["a"] = node.Pin("def main(v):\n    return exec(\"plan.challenge\",3,v)")
	n := p.Nodes["a"]
	n.Capabilities = append(n.Capabilities, capabilities.PublishChallenge)
	p.Nodes["a"] = n
	e = start(p)
	e.Start.Authority.Allowed = n.Capabilities
	e.Start.Authority.Human.Grants = n.Capabilities
	rt := handler(func(ctx context.Context, x run.Execute) (run.Observation, error) {
		return steps.Run(ctx, x, func(ctx context.Context, x run.Execute) (run.Observation, error) {
			return run.Observation{}, steps.Publish(ctx, "record", "", ".skyra/conversion/file.json", []byte("{}"), func() error { panic("unauthorized publication") })
		})
	})
	s := shell.Shell{Program: p, Journal: &logbook{}, Runtime: rt}
	if err := s.Drive(context.Background(), &e); err != nil || !strings.Contains(s.State.Result.Error, "unauthorized composite step") {
		t.Fatal(err, s.State.Result)
	}
}

// The challenger is a model step of the built-in program. Its suite is
// published once, under the challenge grant, and verification uses it.
func TestCompositeChallenge(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for path, text := range map[string]string{"go.mod": "module demo\ngo 1.25\n", "count.go": "package demo\n// count returns the byte count.\nfunc count(s string) int {return len(s)}\n"} {
		if err = root.WriteFile(path, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	snapshot, err := project.Scan(root)
	if err == nil {
		snapshot, err = project.Save(root, snapshot)
	}
	if err != nil {
		t.Fatal(err)
	}
	var q native.Request
	for id, n := range snapshot.Project.Nodes {
		if n.Name == "count" {
			q = native.Request{TreeID: snapshot.Project.ID, Node: id, Revision: n.Revision}
		}
	}
	raw, _ := json.Marshal(q)
	var systems []string
	ask := func(system, input string) (string, error) {
		systems = append(systems, system)
		if strings.HasPrefix(system, "Design adversarial inputs") {
			return `[{"input":"abc","expected":3},{"input":"","unsure":true}]`, nil
		}
		return "func count(s string) int { n := len(s); return n }", nil
	}
	run1 := func(op string) (native.Report, *logbook, string) {
		p, e := planned(op)
		e.Start.Input = string(raw)
		e.Start.Authority.Human.EntryInput = string(raw)
		l := &logbook{}
		s := shell.Shell{Program: p, Journal: l, Runtime: plan.Service{Directory: root.Name(), Operation: op, Ask: ask}}
		if err := s.Drive(context.Background(), &e); err != nil || s.State.Result.Error != "" {
			t.Fatal(op, err, s.State.Result.Error)
		}
		var report native.Report
		json.Unmarshal([]byte(s.State.Result.Value), &report)
		return report, l, s.State.Result.Value
	}
	_, l, out := run1("challenge")
	var steps []string
	for _, rec := range l.records {
		if rec.Intent != nil {
			steps = append(steps, rec.Intent.Execute.Pipeline.Next.Name)
		}
	}
	if strings.Join(steps, ",") != "plan,challenger,challenge" || !strings.Contains(out, `"abc"`) {
		t.Fatal(steps, out)
	}
	report, _, _ := run1("reconstruct")
	q.Candidate = report.Candidate
	raw, _ = json.Marshal(q)
	report, _, _ = run1("verify")
	if len(report.Samples.ChallengeResults) != 2 || report.Samples.AgreementCounts["all_agree"] != 1 || report.Samples.AgreementCounts["unsure"] != 1 {
		t.Fatal(report.Samples)
	}
	if len(systems) != 2 {
		t.Fatal(systems)
	}
}
