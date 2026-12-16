// Package studio registers Studio's directory-scoped tools and the native
// project services used by the Plan inspector and review buttons.
package studio

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"skyra/system/kernel/run"
	batches "skyra/typesys-prototype/experiment/101-implementation-commits"
	approvals "skyra/typesys-prototype/experiment/103-pending-approvals"
	challenges "skyra/typesys-prototype/experiment/104-isolated-challenges"
	decisions "skyra/typesys-prototype/experiment/106-decision-records"
	revisions "skyra/typesys-prototype/experiment/107-behavior-revisions"
	guide "skyra/typesys-prototype/experiment/109-on-demand-help"
	writes "skyra/typesys-prototype/experiment/85-first-writes"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	queries "skyra/typesys-prototype/experiment/93-conversion"
	commits "skyra/typesys-prototype/experiment/94-tree-commits"
	rebuild "skyra/typesys-prototype/experiment/96-think-reconstruction"
	verification "skyra/typesys-prototype/experiment/97-think-verification"
	evidence "skyra/typesys-prototype/experiment/98-verification-evidence"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

type Call struct {
	Exec     node.Exec
	Native   bool
	Receipts map[int]any
}
type Provider interface {
	Exec(context.Context, run.Execute) (run.Observation, error)
	Isolated(context.Context, string, string) (string, error)
}
type Runtime struct {
	Node      node.Node
	Human     capabilities.Human
	Model     Provider
	Think     bool
	Native    bool
	Pending   map[string]*project.Proposal
	Workspace *writes.Shell
}

func (r *Runtime) Exec(ctx context.Context, x run.Execute) (run.Observation, error) {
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
	var result node.Observation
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
	if p := commits.Published(c.Exec, result); p != nil && r.Pending != nil {
		r.Pending[p.ID] = p
	}
	data, err := json.Marshal(result)
	o.Outcome.Value = string(data)
	return o, err
}

// Bind checks that a projected command matches its kernel operation and
// rewrites it to act on exactly the path the kernel resolved, relative to
// root, the directory the program's workspace paths are relative to. A
// composite tool must name its descriptor's root. Its operand list is data
// for the tool.
func Bind(e node.Exec, x run.Execute, root string) (node.Exec, bool, error) {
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

// LegacyHuman projects a Human column into the prototype's grant value.
// Only prototype help and conversion services read it, for their own
// listings and argument checks. Authority comes from the kernel approval.
// Removed with the prototype dependency.
func LegacyHuman(names []string) (capabilities.Human, error) { return capabilities.New(names) }

// The selected service owns its argument validation. Route directly to
// the implementation instead of falling through historical image wrappers.
func (r *Runtime) project(ctx context.Context, c Call) node.Observation {
	x := c.Exec
	a := x.Argv
	isolated := func(system, input string) (string, error) { return r.Model.Isolated(ctx, system, input) }
	if a[0] == "help" || a[0] == capabilities.Command {
		var docs guide.Effects
		docs.Human = r.Human
		docs.Node = r.Node
		return docs.Exec(x)
	}
	var read queries.Effects
	read.Node = r.Node
	read.Human = r.Human
	read.Versioned = true
	read.Ask = isolated
	if a[0] != "conversion" || len(a) < 2 {
		return read.Exec(x)
	}
	op := a[1]
	if !r.Native && (op == "build" || op == "verify" || op == "draft_verify") {
		return node.Observation{Exit: 1, Stderr: "Native Go is off"}
	}
	switch op {
	case "pending":
		var svc approvals.Effects
		svc.Human = r.Human
		svc.Node = r.Node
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
	case "samples":
		var svc evidence.Effects
		svc.Human = r.Human
		svc.Node = r.Node
		return svc.Exec(x)
	case "reconstruct":
		var svc rebuild.Effects
		svc.Node = r.Node
		svc.Human = r.Human
		svc.Versioned = true
		svc.Context = ctx
		svc.Generate = isolated
		return svc.Exec(x)
	case "challenge":
		var svc challenges.Effects
		svc.Node = r.Node
		svc.Human = r.Human
		svc.Versioned = true
		svc.Context = ctx
		svc.GenerateInputs = isolated
		return svc.Exec(x)
	case "verify", "build":
		var svc verification.Effects
		svc.Node = r.Node
		svc.Human = r.Human
		svc.Versioned = true
		svc.Context = ctx
		svc.Native = r.Native
		return svc.Exec(x)
	case "propose":
		var draft struct{ Implementations []json.RawMessage }
		if len(a) == 3 && json.Unmarshal([]byte(a[2]), &draft) == nil && draft.Implementations != nil {
			var svc batches.Effects
			svc.Node = r.Node
			svc.Human = r.Human
			svc.Versioned = true
			svc.Context = ctx
			svc.Native = r.Native
			return svc.Exec(x)
		}
		return (&commits.Effects{Effects: read}).Exec(x)
	case "callers", "dependencies", "tests", "history":
		var svc decisions.Effects
		svc.Node = r.Node
		svc.Human = r.Human
		svc.Versioned = true
		svc.Context = ctx
		return svc.Exec(x)
	default:
		if strings.HasPrefix(op, "draft_") {
			var svc revisions.Effects
			svc.Node = r.Node
			svc.Human = r.Human
			svc.Versioned = true
			svc.Context = ctx
			svc.Native = r.Native
			svc.Generate = isolated
			svc.GenerateInputs = isolated
			return svc.Exec(x)
		}
		return read.Exec(x)
	}
}
