// Package studio registers Studio's directory-scoped tools and the native
// project services used by the Plan inspector and review buttons.
package studio

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"skyra/system/runtime/steps"
	"slices"
	"time"

	"skyra/system/image/studio/act"
	"skyra/system/kernel/run"
	"skyra/system/runtime/executables/studio/conversion"
	"skyra/system/runtime/executables/studio/writes"
	project "skyra/system/runtime/project"
)

type Call struct {
	Exec     act.Exec
	Native   bool
	Receipts map[int]any
}
type Provider interface {
	Exec(context.Context, run.Execute) (run.Observation, error)
	Isolated(context.Context, string, string) (string, error)
}
type Runtime struct {
	Node      act.Entry
	Human     conversion.Human
	Model     Provider
	Think     bool
	Native    bool
	Pending   map[string]*project.Proposal
	Workspace *writes.Shell
}

func (r *Runtime) Exec(ctx context.Context, x run.Execute) (run.Observation, error) {
	return steps.Run(ctx, x, r.exec)
}
func (r *Runtime) exec(ctx context.Context, x run.Execute) (run.Observation, error) {
	var o run.Observation
	switch x.Operation {
	case "model":
		turn, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		return r.Model.Exec(turn, x)
	case "cd":
		// The kernel checked the directory against the frame's descriptors.
		// Only existence and kind remain.
		return o, IsDir(r.Node.Directory, x.Path)
	case "pwd":
		return o, nil
	}
	var c Call
	if err := json.Unmarshal([]byte(x.Value), &c); err != nil {
		return o, err
	}
	if c.Native != r.Native {
		return o, errors.New("mismatched Native Go setting")
	}
	exec, composite, err := Bind(c.Exec, x, r.Node.Directory)
	if err != nil {
		return o, err
	}
	var result act.Observation
	switch {
	case composite:
		result = r.project(ctx, Call{Exec: exec, Native: c.Native, Receipts: c.Receipts})
	case r.Think:
		result = r.Workspace.ExecHeld(exec)
	default:
		result = r.Workspace.Exec(exec)
	}
	if result.Origin == "" {
		result.Origin = c.Exec.Directory
	}
	if p := conversion.Published(c.Exec, result); p != nil && r.Pending != nil {
		r.Pending[p.ID] = p
	}
	o.Failed = result.Exit != 0
	data, err := json.Marshal(result)
	o.Outcome.Value = string(data)
	return o, err
}

// Bind checks that a projected command matches its kernel operation and
// rewrites it to act on exactly the path the kernel resolved, relative to
// root, the directory the program's workspace paths are relative to. A
// composite tool must name its descriptor's root. Its operand list is data
// for the tool.
func Bind(e act.Exec, x run.Execute, root string) (act.Exec, bool, error) {
	a := e.Argv
	mismatch := errors.New("mismatched Studio operation")
	if len(a) == 0 {
		return e, false, mismatch
	}
	composite := ""
	switch a[0] {
	case "help", "capabilities", "judge":
		composite = a[0]
	case "tree":
		composite = "project.tree"
	case "conversion":
		if len(a) > 1 {
			composite = "conversion." + a[1]
		}
	}
	if composite != "" {
		if x.Operation != composite || (x.Path != "" && x.Path != ".") {
			return e, false, mismatch
		}
		return e, true, nil
	}
	if x.Operation != a[0] || x.Path == "" {
		return e, false, mismatch
	}
	e.Argv = slices.Clone(a)
	e.Origins = nil
	index := -1
	switch args := len(a) - 1 - e.FlagCount; {
	case (a[0] == "ls" || a[0] == "du") && args == 0:
	case a[0] == "grep" && args == 2:
		index = e.FlagCount + 2
	case a[0] == "write" || a[0] == "edit" || a[0] == "mkdir":
		if len(a) > 1 {
			index = 1
		}
	case args == 1:
		index = e.FlagCount + 1
	}
	if index < 0 {
		e.Directory = filepath.Join(root, filepath.FromSlash(x.Path))
		return e, false, nil
	}
	e.Directory = root
	e.Argv[index] = filepath.FromSlash(x.Path)
	return e, false, nil
}

// IsDir reports whether a workspace path names a directory without
// following a link out of the workspace.
func IsDir(workspace, rel string) error {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Stat(filepath.FromSlash(rel))
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return errors.New("not a directory")
	}
	return nil
}

// project routes a composite tool to the conversion service. The service
// decides each operation with the prototype's own checks.
func (r *Runtime) project(ctx context.Context, c Call) act.Observation {
	x := c.Exec
	a := x.Argv
	if len(a) > 1 && a[0] == "conversion" && !r.Native && (a[1] == "build" || a[1] == "verify" || a[1] == "draft_verify") {
		return act.Observation{Exit: 1, Stderr: "Native Go is off"}
	}
	isolated := func(system, input string) (string, error) { return r.Model.Isolated(ctx, system, input) }
	svc := conversion.Service{Node: r.Node, Human: r.Human, Context: ctx, Native: r.Native, Ask: isolated, Generate: isolated, GenerateInputs: isolated}
	svc.Pending = func() (map[string]*project.Proposal, map[int]any, error) {
		root, err := os.OpenRoot(r.Node.Directory)
		if err != nil {
			return nil, nil, err
		}
		defer root.Close()
		decisions, err := project.ReviewDecisions(root, r.Pending)
		if err != nil {
			return nil, nil, err
		}
		open := map[string]*project.Proposal{}
		for id, p := range r.Pending {
			if _, ok := decisions[id]; !ok {
				open[id] = p
			}
		}
		return open, c.Receipts, nil
	}
	return svc.Exec(x)
}
