package run

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/catalog"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/node"
	"skyra/system/kernel/process"
	"slices"
	"strconv"
	"strings"
)

func (r *Run) enter(p node.Program, parent *process.Frame, id, input string, spawn bool) (int, error) {
	n, err := capabilities.Enter(p, r.Authority, id)
	if err != nil {
		return 0, err
	}
	if !valid(input, p.Limits.Bytes) || len(r.Frames) >= p.Limits.Frames {
		return 0, errors.New("frame or input limit")
	}
	f := &process.Frame{ID: len(r.Frames) + 1, Node: id, Directory: n.Directory, Input: input, Intent: p.Intents[n.Intent], Digest: p.Images[n.Image].Digest, Grants: slices.Clone(n.Capabilities), Results: map[int]process.Outcome{}}
	if parent != nil {
		f.Parent = parent.ID
	}
	f.Caps = r.limits(p)
	for _, b := range n.Bindings {
		if slices.ContainsFunc(b.Rights, capabilities.Mutates) && r.conflict(f.Parent, b.Path) {
			return 0, errors.New("overlapping write region: " + b.Path)
		}
	}
	if parent != nil {
		f.Parent = parent.ID
		f.PID = parent.PID
	}
	if spawn {
		if len(r.Processes) >= p.Limits.Processes {
			return 0, errors.New("process limit")
		}
		f.PID = len(r.Processes) + 1
		r.Processes[f.PID] = &process.Process{ID: f.PID, Root: f.ID, RuntimeVersion: node.Interface, Resources: handles.Table{}}
		r.processes[f.PID] = true
	}
	f.Descriptors, err = r.process(f.PID).Resources.Bind(n.Bindings)
	if err != nil {
		if spawn {
			delete(r.Processes, f.PID)
		}
		return 0, err
	}
	if parent != nil {
		parent.Children = append(parent.Children, f.ID)
	}
	r.Frames[f.ID] = f
	r.frames[f.ID] = true
	r.Runnable = append(r.Runnable, f.ID)
	return f.ID, nil
}

// resume answers a frame's request. f must be a frame this step may write.
func (r *Run) resume(f *process.Frame, o process.Outcome) {
	ex := process.Exchange{Request: f.Wait, Outcome: o}
	f.History = f.History.Append(ex)
	f.HistoryLen++
	f.HistoryHash = process.Chain(f.HistoryHash, ex)
	f.Wait = process.Request{}
	f.WaitingFor = 0
	r.Runnable = append(r.Runnable, f.ID)
}

func (r *Run) advance(p node.Program, m Machine) (*Work, error) {
	f := r.frame(r.Runnable[0])
	r.Runnable = r.Runnable[1:]
	if f.Pipeline != nil {
		return r.stageWork(f), nil
	}
	n := p.Nodes[f.Node]
	end, err := m.end(r.ID, p.Images[n.Image].Source, n.Directory, *f, p.Limits.Steps)
	if err != nil {
		return nil, err
	}
	if end.Request == nil {
		if !valid(end.Result.Value, p.Limits.Bytes) {
			end.Result = process.Outcome{Error: "frame result exceeds byte limit"}
		}
		r.finish(f, end.Result)
		return nil, nil
	}
	q := *end.Request
	if q.Generation != f.Generation {
		f.Generation = q.Generation
		f.Reads = nil
		f.ReadsHash = ""
		f.Notices = nil
	}
	f.Wait = q
	reply := func(v string) (*Work, error) { r.resume(f, process.Outcome{Value: v}); return nil, nil }
	deny := func(reason string) (*Work, error) { r.resume(f, process.Outcome{Error: reason}); return nil, nil }
	if !valid(q.Value, p.Limits.Bytes) || !valid(q.System, p.Limits.Bytes) || !valid(q.Path+q.Rights, p.Limits.Bytes) {
		return deny("request too large")
	}
	switch q.Op {
	case "call", "start", "spawn":
		spawn := q.Op == "spawn"
		route, err := capabilities.Route(p, f.Node, q.Target, q.Value, spawn)
		if err != nil {
			return deny(err.Error())
		}
		wait := q.Op == "call"
		if spawn {
			wait = route.Mode == "sync"
		}
		if (wait && route.Mode == "async") || (!wait && route.Mode == "sync") {
			return deny("route mode denied")
		}
		id, err := r.enter(p, f, q.Target, q.Value, spawn)
		if err != nil {
			return deny(err.Error())
		}
		if wait {
			f.WaitingFor = id
			return nil, nil
		}
		return reply(strconv.Itoa(id))
	case "join":
		if q.FD != 0 {
			if !slices.Contains(f.Children, q.FD) {
				return deny("not a child handle")
			}
			if result, ok := f.Results[q.FD]; ok {
				r.resume(f, result)
			} else {
				f.WaitingFor = q.FD
			}
			return nil, nil
		}
		if len(f.Results) == len(f.Children) {
			r.join(f)
		}
		return nil, nil
	case "exit":
		for _, w := range r.Outstanding {
			if r.Frames[w.Frame].PID == f.PID {
				return deny("process has outstanding work")
			}
		}
		r.exit(f.PID, process.Outcome{Value: q.Value})
		return nil, nil
	case "send":
		if !slices.Contains(p.Endpoints[q.Target].Senders, f.Node) {
			return deny("sender denied")
		}
		if err := r.send(p, Message{q.Target, q.Value, f.ID}); err != nil {
			return deny(err.Error())
		}
		return reply("")
	case "receive":
		if !slices.Contains(p.Endpoints[q.Target].Receivers, f.Node) {
			return deny("receiver denied")
		}
		for i, m := range r.Messages {
			if m.Endpoint == q.Target {
				r.Messages = slices.Delete(r.Messages, i, i+1)
				return reply(m.Value)
			}
		}
		r.Receivers = append(r.Receivers, f.ID)
		return nil, nil
	}
	w := &Work{Frame: f.ID}
	table := r.Processes[f.PID].Resources
	switch q.Op {
	case "open":
		if slices.ContainsFunc(strings.Fields(q.Rights), capabilities.Mutates) {
			name, err := handles.Beneath(f.Descriptors[q.FD].Path, q.Path)
			if err != nil || r.conflict(f.ID, name) {
				return deny("overlapping write region: " + name)
			}
		}
		table = r.process(f.PID).Resources
		// Logical: replay derives the same number without touching the disk.
		fd, err := table.Open(f.Descriptors, q.FD, q.Path, strings.Fields(q.Rights))
		if err != nil {
			return deny(err.Error())
		}
		return reply(strconv.Itoa(fd))
	case "pwd":
		return reply(f.Directory)
	case "cd":
		// cd names its target as a path relative to the working directory.
		dir := path.Join(f.Directory, q.Path)
		if q.Path == "" || path.IsAbs(q.Path) || !fs.ValidPath(dir) || !beneath(f.Descriptors, dir) {
			return deny("directory denied")
		}
		w.Execute = &Execute{Operation: "cd", Directory: f.Directory, Path: dir}
		return w, nil
	}
	// Notify, reply, help and model are granted by name. Every other operation
	// is in the closed table and needs its declared capabilities and rights.
	op, known := capabilities.Lookup(q.Op)
	if !known && !slices.Contains(capabilities.Primitives, q.Op) {
		return deny("operation denied: " + q.Op)
	}
	if !known && !slices.Contains(f.Grants, q.Op) {
		return deny("operation denied: " + q.Op)
	}
	for _, c := range op.Capabilities {
		if !slices.Contains(f.Grants, c) {
			return deny("operation denied: " + q.Op + " requires " + c)
		}
	}
	def := capabilities.Definition(q.Op)
	if r.atLimit(def.Kind, f.Caps) {
		f.Queued = def.Kind
		return nil, nil
	}
	switch {
	case q.Op == "notify":
		w.Deliver = &Deliver{Status: q.Status}
	case q.Op == "reply":
		w.Deliver = &Deliver{Reply: q.Value}
	case q.Op == "help":
		w.Execute = &Execute{Operation: q.Op, Value: q.Value}
	case q.Op == "model":
		w.Execute = &Execute{Operation: q.Op, System: q.System, Value: modelInput(f, q.Value), Conversation: r.Conversations[f.ID]}
	case len(op.Rights) == 0:
		// A composite tool that touches no workspace file.
		w.Execute = &Execute{Operation: q.Op, Directory: f.Directory, Value: q.Value}
	default:
		name, err := table.Resolve(f.Descriptors, q.FD, q.Path, op.Rights...)
		if err != nil {
			return deny(err.Error())
		}
		if def.Mutates && r.conflict(f.ID, name) {
			return deny("write region lent: " + name)
		}
		// The intent carries the resolved workspace path, so the journal
		// records exactly which file the operation touches.
		w.Execute = &Execute{Operation: q.Op, Directory: f.Directory, Path: name, FD: q.FD, Value: q.Value}
	}
	if w.Execute != nil && catalog.Composite(q.Op) {
		if err := r.pipeline(p, f, *w.Execute); err != nil {
			return deny(err.Error())
		}
		return nil, nil
	}
	return w, nil
}

// A working directory must lie beneath a descriptor the frame holds with
// read or list.
func beneath(d handles.Descriptors, dir string) bool {
	for _, b := range d {
		if capabilities.Within(b.Path, dir) && (slices.Contains(b.Rights, capabilities.Read) || slices.Contains(b.Rights, capabilities.List)) {
			return true
		}
	}
	return false
}

func (r *Run) send(p node.Program, m Message) error {
	if !valid(m.Value, p.Limits.Bytes) {
		return errors.New("message too large")
	}
	for i, id := range r.Receivers {
		if r.Frames[id].Wait.Target == m.Endpoint {
			r.Receivers = slices.Delete(r.Receivers, i, i+1)
			r.resume(r.frame(id), process.Outcome{Value: m.Value})
			return nil
		}
	}
	if len(r.Messages) >= p.Limits.Messages {
		return errors.New("queue full")
	}
	r.Messages = append(r.Messages, m)
	return nil
}
func (r *Run) join(f *process.Frame) {
	values := make([]process.Outcome, 0, len(f.Children))
	for _, id := range f.Children {
		values = append(values, f.Results[id])
	}
	b, _ := json.Marshal(values)
	r.resume(f, process.Outcome{Value: string(b)})
}

// Returning ancestors retain their stack position until all branches drain.
func (r *Run) finish(f *process.Frame, o process.Outcome) {
	f.Result = o
	f.Finished = true
	r.process(f.PID).Resources.Release(f.Descriptors)
	f.Descriptors = nil
	delete(r.Conversations, f.ID)
	r.collect(f)
}
func (r *Run) collect(f *process.Frame) {
	if !f.Finished || len(f.Results) != len(f.Children) {
		return
	}
	if r.Processes[f.PID].Root == f.ID {
		r.process(f.PID).Exited = true
	}
	if f.Parent == 0 {
		r.Result = f.Result
		r.Complete = true
		for _, p := range r.Processes {
			if !p.Exited {
				r.Complete = false
			}
		}
		if r.Complete {
			r.Messages = nil
		}
		return
	}
	parent := r.frame(f.Parent)
	parent.Results[f.ID] = f.Result
	if parent.Finished {
		r.collect(parent)
	} else if parent.WaitingFor == f.ID {
		r.resume(parent, f.Result)
	} else if parent.Wait.Op == "join" && len(parent.Results) == len(parent.Children) {
		r.join(parent)
	}
}
func (r *Run) exit(pid int, o process.Outcome) {
	proc := r.process(pid)
	inProcess := func(id int) bool { return r.Frames[id].PID == pid }
	r.Runnable = slices.DeleteFunc(r.Runnable, inProcess)
	r.Receivers = slices.DeleteFunc(r.Receivers, inProcess)
	for id, f := range r.Frames {
		if f.PID != pid {
			continue
		}
		f = r.frame(id)
		proc.Resources.Release(f.Descriptors)
		f.Descriptors = nil
		delete(r.Conversations, f.ID)
		f.Finished = true
		f.Wait = process.Request{}
		f.WaitingFor = 0
		f.Result = process.Outcome{Error: "process exited"}
	}
	root := r.frame(proc.Root)
	root.Result = o
	// Keep live spawned processes attached to the exiting root.
	root.Children = nil
	root.Results = map[int]process.Outcome{}
	for id := 1; id <= len(r.Frames); id++ {
		child := r.Frames[id]
		if child.Parent != 0 && inProcess(child.Parent) && child.PID != pid && !r.Processes[child.PID].Exited {
			child = r.frame(id)
			child.Parent = root.ID
			root.Children = append(root.Children, id)
		}
	}
	r.collect(root)
}

// Cancellation is a host event, independent of stopping a worker for handoff.
func (r *Run) cancel() {
	r.Runnable = nil
	r.Receivers = nil
	r.Messages = nil
	clear(r.Conversations)
	for id := range r.Frames {
		f := r.frame(id)
		if !f.Finished {
			f.Result = process.Outcome{Error: "cancelled"}
		}
		f.Finished = true
		f.Wait = process.Request{}
		f.WaitingFor = 0
		r.process(f.PID).Resources.Release(f.Descriptors)
		f.Descriptors = nil
	}
	for pid := range r.Processes {
		r.process(pid).Exited = true
	}
	r.Complete = true
	r.Result = process.Outcome{Error: "cancelled"}
}
