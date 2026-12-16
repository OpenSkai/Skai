package run

import (
	"errors"
	"io/fs"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/catalog"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/node"
	"skyra/system/kernel/process"
	"slices"
	"strings"
)

func (x Execute) Definition() capabilities.Executable {
	if x.Pipeline == nil {
		return capabilities.Definition(x.Operation)
	}
	s := x.Pipeline.Next
	d := capabilities.Executable{Kind: s.Kind, Recovery: capabilities.Repeat}
	if s.Path != "" {
		d.Mutates = true
		d.Recovery = capabilities.Unknowable
		if s.Before != "" && s.After != "" {
			d.Recovery = capabilities.Witness
		}
	}
	return d
}

// The caller has already passed the operation and descriptor checks. The
// built-in gets a read view and only the grants declared by this route.
func (r *Run) pipeline(p node.Program, parent *process.Frame, x Execute) error {
	if len(r.Frames) >= p.Limits.Frames || x.Path != "." {
		return errors.New("composite requires a workspace root and a free frame")
	}
	op, _ := capabilities.Lookup(x.Operation)
	f := &process.Frame{ID: len(r.Frames) + 1, Parent: parent.ID, PID: parent.PID, Directory: x.Directory, Node: "builtin/" + x.Operation, Digest: catalog.Digest, Caps: parent.Caps, Grants: slices.Clone(op.Capabilities), Wait: parent.Wait, Pipeline: &process.Pipeline{Next: process.Stage{Name: "plan"}}}
	d, err := r.process(f.PID).Resources.Bind([]handles.Binding{{FD: x.FD, Path: ".", Rights: []string{"read", "list"}}})
	if err != nil {
		return err
	}
	f.Descriptors = d
	parent.WaitingFor = f.ID
	parent.Children = append(parent.Children, f.ID)
	r.Frames[f.ID] = f
	r.frames[f.ID] = true
	r.Runnable = append(r.Runnable, f.ID)
	return nil
}

func (r *Run) stageWork(f *process.Frame) *Work {
	s := f.Pipeline.Next
	if r.atLimit(s.Kind, f.Caps) {
		f.Queued = s.Kind
		return nil
	}
	var expected *Expectation
	if s.After != "" {
		expected = &Expectation{Before: s.Before, After: s.After}
	}
	return &Work{Frame: f.ID, Execute: &Execute{Expected: expected, Operation: f.Wait.Op, Path: ".", Directory: f.Directory, FD: f.Wait.FD, Value: f.Wait.Value, Pipeline: f.Pipeline}}
}

func (r *Run) provision(f *process.Frame, s process.Stage) error {
	if s == (process.Stage{Name: "plan"}) {
		return nil
	}
	op := f.Wait.Op
	denied := errors.New("unauthorized composite step: " + s.Name)
	switch s.Kind {
	case "model":
		if !slices.Contains(f.Grants, "model") || s.Path != "" {
			return denied
		}
	case "exec":
		if !slices.Contains(f.Grants, capabilities.NativeGo) {
			return denied
		}
	case "":
		if s.Path == "" {
			return denied
		}
	default:
		return denied
	}
	if s.Path == "" {
		return nil
	}
	if !fs.ValidPath(s.Path) || s.Path == "." {
		return denied
	}
	right := "write"
	switch s.Name {
	case "record":
		if !slices.Contains(f.Grants, capabilities.PublishEvidence) || !strings.HasPrefix(s.Path, ".skyra/conversion/") || !strings.HasSuffix(s.Path, ".json") {
			return denied
		}
	case "challenge":
		if !slices.Contains(f.Grants, capabilities.PublishChallenge) || !strings.HasSuffix(op, "challenge") || !strings.HasPrefix(s.Path, ".skyra/challenges/") {
			return denied
		}
	case "build":
		if !slices.Contains(f.Grants, capabilities.PublishRuntime) || !strings.HasSuffix(op, ".build") || !strings.HasPrefix(s.Path, "build/runtimes/") || !strings.HasSuffix(s.Path, "/skyra-node") {
			return denied
		}
	case "apply":
		if op != "plan.apply" {
			return denied
		}
		right = "edit"
		if _, err := r.Processes[f.PID].Resources.Resolve(r.Frames[f.Parent].Descriptors, f.Wait.FD, s.Path, right); err != nil {
			return err
		}
	default:
		return denied
	}
	if r.conflict(f.ID, s.Path) {
		return errors.New("overlapping write region: " + s.Path)
	}
	fd := f.Wait.FD + 1
	d, err := r.process(f.PID).Resources.Bind([]handles.Binding{{FD: fd, Path: s.Path, Rights: []string{right}}})
	if err != nil {
		return err
	}
	f.Descriptors[fd] = d[fd]
	return nil
}

func (r *Run) stageResult(p node.Program, w Work, tx int, o *Observation) error {
	f := r.frame(w.Frame)
	flow := *f.Pipeline
	if flow.Branch {
		return r.joinCheck(f, o)
	}
	if o.Receipt != nil {
		if o.Receipt.Stage != flow.Next {
			return ErrResponse
		}
		flow.Done = append(slices.Clone(flow.Done), *o.Receipt)
		if flow.Next.Path != "" && o.Receipt.Outcome.Error == "" {
			r.invalidate(f.ID, tx, flow.Next.Path)
		}
	}
	if len(o.Parallel) > 0 && o.Outcome.Error == "" {
		f.Pipeline = &flow
		return r.forkChecks(p, f, o.Parallel)
	}
	if o.Next == nil || o.Outcome.Error != "" {
		r.finish(f, o.Outcome)
		return nil
	}
	if flow.Next.Name != "plan" && o.Receipt == nil {
		return ErrResponse
	}
	if b, ok := f.Descriptors[f.Wait.FD+1]; ok {
		r.process(f.PID).Resources.Release(handles.Descriptors{b.FD: b})
		delete(f.Descriptors, b.FD)
	}
	flow.Next = *o.Next
	if err := r.provision(f, flow.Next); err != nil {
		r.finish(f, process.Outcome{Error: err.Error()})
		return nil
	}
	f.Pipeline = &flow
	r.Runnable = append(r.Runnable, f.ID)
	return nil
}

// A fork is restricted to private checks. Publishing always happens after
// the join, under one exclusive descriptor.
func (r *Run) forkChecks(p node.Program, f *process.Frame, checks []process.Stage) error {
	if len(r.Frames)+len(checks) > p.Limits.Frames {
		r.finish(f, process.Outcome{Error: "frame limit"})
		return nil
	}
	f.Results = map[int]process.Outcome{}
	for _, s := range checks {
		if s.Kind != "exec" || s.Path != "" || !slices.Contains(f.Grants, capabilities.NativeGo) {
			return ErrResponse
		}
		d, err := r.process(f.PID).Resources.Bind([]handles.Binding{f.Descriptors[f.Wait.FD]})
		if err != nil {
			return err
		}
		child := &process.Frame{ID: len(r.Frames) + 1, PID: f.PID, Parent: f.ID, Directory: f.Directory, Node: f.Node + "/" + s.Name, Digest: f.Digest, Caps: f.Caps, Grants: []string{capabilities.NativeGo}, Wait: f.Wait, Descriptors: d, Pipeline: &process.Pipeline{Branch: true, Next: s, Done: f.Pipeline.Done}}
		r.Frames[child.ID] = child
		r.frames[child.ID] = true
		f.Children = append(f.Children, child.ID)
		r.Runnable = append(r.Runnable, child.ID)
	}
	return nil
}

func (r *Run) joinCheck(f *process.Frame, o *Observation) error {
	result := o.Outcome
	if o.Receipt != nil && o.Receipt.Stage == f.Pipeline.Next {
		result = o.Receipt.Outcome
	} else if result.Error == "" {
		return ErrResponse
	}
	r.finish(f, result)
	parent := r.frame(f.Parent)
	if len(parent.Results) != len(parent.Children) {
		return nil
	}
	flow := *parent.Pipeline
	flow.Done = slices.Clone(flow.Done)
	for _, id := range parent.Children {
		flow.Done = append(flow.Done, process.Receipt{Stage: r.Frames[id].Pipeline.Next, Outcome: parent.Results[id]})
	}
	flow.Next = process.Stage{Name: "plan"}
	parent.Pipeline = &flow
	r.Runnable = append(r.Runnable, parent.ID)
	return nil
}
