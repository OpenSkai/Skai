package studio

import (
	"context"
	"crypto/rand"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"skyra/system/host/provider"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/journal"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
	tools "skyra/system/runtime/executables/studio"
	writes "skyra/system/runtime/executables/studio/writes"

	"skyra/system/image/studio/act"
)

//go:embed tree_act.star
var treeAct string

//go:embed tree_think.star
var treeThink string

type treeSlot struct {
	Node      act.Entry
	FD        int
	Children  []string
	Workspace string
}
type treeRuntime struct {
	model     provider.Claude
	roots     map[int]*writes.Shell
	dirs      map[int]string
	receipts  io.Writer
	human     []string
	workspace string
}

// beneath rewrites a workspace path the kernel resolved as relative to the
// directory bound to a node's descriptor.
func beneath(dir, name string) string {
	if dir == "." || dir == "" {
		return name
	}
	if name == dir {
		return "."
	}
	return strings.TrimPrefix(name, dir+"/")
}

func (t *treeRuntime) Exec(ctx context.Context, x run.Execute) (run.Observation, error) {
	var out run.Observation
	switch x.Operation {
	case "model":
		turn, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		return t.model.Exec(turn, x)
	case "planner.save":
		tree, err := LoadPlan([]byte(x.Value))
		if err != nil {
			return out, err
		}
		if err = within(t.human, tree.Executables); err != nil {
			return out, err
		}
		data, err := tree.YAML()
		if err != nil {
			return out, err
		}
		f, err := os.CreateTemp(t.workspace, "tree-*.yaml")
		if err != nil {
			return out, err
		}
		_, err = f.Write(data)
		if err == nil {
			err = f.Sync()
		}
		err = errors.Join(err, f.Close())
		if err != nil {
			os.Remove(f.Name())
			return out, err
		}
		out.Outcome.Value = f.Name()
		return out, nil
	case "cd":
		return out, tools.IsDir(t.workspace, x.Path)
	case "pwd":
		return out, nil
	}
	var c tools.Call
	if err := json.Unmarshal([]byte(x.Value), &c); err != nil {
		return out, err
	}
	workspace := t.roots[x.FD]
	if workspace == nil {
		return out, errors.New("unbound tree request")
	}
	local := x
	local.Path = beneath(t.dirs[x.FD], x.Path)
	exec, composite, err := tools.Bind(c.Exec, local, filepath.Join(t.workspace, t.dirs[x.FD]))
	if err != nil || composite {
		return out, errors.New("unbound tree request")
	}
	obs := workspace.Exec(exec)
	out.Failed = obs.Exit != 0
	if obs.Origin == "" {
		obs.Origin = c.Exec.Directory
	}
	if obs.Exit == 0 && mutates(c.Exec.Argv[:1]) {
		fmt.Fprintf(t.receipts, "Changed in %q\n%s", x.Path, obs.Stdout)
	}
	out.Outcome.Value = encode(obs)
	return out, nil
}

// Build a synchronous route for each validated YAML edge. Open every root
// under its parent's real directory before the first model or tool call.
func (t *treeRuntime) add(p *node.Program, tree Tree, parent *os.Root, parentDir, parentID string) error {
	dir := filepath.Clean(tree.Directory)
	rel, err := filepath.Rel(parentDir, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return errors.New("invalid child scope")
	}
	root, err := parent.OpenRoot(rel)
	if err != nil {
		return err
	}
	defer root.Close()
	n := writes.Local(tree.Entry)
	n.Directory = filepath.Join(t.workspace, dir)
	fd := 3 + len(t.roots)
	id := fmt.Sprintf("node-%d", fd)
	w, err := writes.OpenAt(root, n)
	if err != nil {
		return err
	}
	t.roots[fd] = w
	t.dirs[fd] = filepath.ToSlash(dir)
	rights := Rights(n.Executables)
	caps := append([]string{"model", "notify"}, rights...)
	if n.Image == "think" {
		caps = append(caps, "create")
	}
	// Each node's descriptor is the workspace directory attenuated to the
	// node's own directory and the rights its commands need.
	nn := node.Node{Name: n.Goal, Parent: parentID, Revision: "1", Image: n.Image, Intent: id, Directory: filepath.ToSlash(dir), Capabilities: caps}
	if len(rights) > 0 {
		nn.Bindings = []handles.Binding{{FD: fd, Path: filepath.ToSlash(dir), Rights: rights}}
	}
	p.Nodes[id] = nn
	slot := treeSlot{Node: n, FD: fd, Workspace: t.workspace}
	for _, child := range tree.Children {
		childID := fmt.Sprintf("node-%d", 3+len(t.roots))
		slot.Children = append(slot.Children, childID)
		p.Routes = append(p.Routes, node.Invocation{From: id, To: childID, Mode: "sync"})
		if err = t.add(p, child, root, dir, id); err != nil {
			return err
		}
	}
	p.Intents[id] = encode(slot)
	return nil
}

func (t *treeRuntime) Deliver(_ context.Context, d run.Deliver) error {
	_, err := fmt.Fprintln(t.receipts, d.Status.Text)
	return err
}

// RunTree runs a reviewed YAML tree, or the planner that proposes one. human
// is the Human column: the commands the person enabled.
func RunTree(ctx context.Context, raw []byte, workspace string, human []string, planning bool, receipts io.Writer) (string, error) {
	human, err := Commands(human)
	if err != nil {
		return "", err
	}
	workspace, err = filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	workspace, err = filepath.EvalSymlinks(workspace)
	if err != nil {
		return "", err
	}
	t := &treeRuntime{workspace: workspace, roots: map[int]*writes.Shell{}, dirs: map[int]string{}, receipts: receipts, human: human}
	defer func() {
		for _, w := range t.roots {
			w.Close()
		}
	}()
	p := node.Program{Revision: "yaml-1", Root: "node-3", Entry: "node-3", Nodes: map[string]node.Node{}, Intents: map[string]string{}, Images: map[string]node.Image{"think": node.Pin(treeThink), "act": node.Pin(treeAct)}, Limits: node.Limits{Frames: 4096, Processes: 1, Messages: 1, Steps: 1000000, Bytes: 64 << 20}}
	machine := run.Machine{Cache: run.NewCache()}
	defer machine.Cache.Close()
	input := ""
	if planning {
		if strings.TrimSpace(string(raw)) == "" {
			return "", errors.New("empty spec.md")
		}
		input = string(raw)
		p.Intents[p.Entry] = PlanPrompt(human)
		p.Images["planner"] = node.Pin("def main(spec):\n    return exec('planner.save', 3, exec('model', value=spec, system=intent))\n")
		p.Nodes[p.Entry] = node.Node{Revision: "1", Image: "planner", Intent: p.Entry, Directory: ".", Capabilities: []string{"model", "write"}, Bindings: []handles.Binding{{FD: 3, Path: ".", Rights: []string{"write"}}}}
	} else {
		tree, err := LoadPlan(raw)
		if err != nil {
			return "", err
		}
		if err = within(human, tree.Executables); err != nil {
			return "", err
		}
		root, err := os.OpenRoot(workspace)
		if err != nil {
			return "", err
		}
		defer root.Close()
		if err = t.add(&p, tree, root, ".", ""); err != nil {
			return "", err
		}
		machine.Interpreter = Definition{Mode: "tree", Human: human}
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	base = filepath.Join(base, "Skyra Studio", "Trees")
	if rel, e := filepath.Rel(workspace, base); e != nil || filepath.IsLocal(rel) {
		return "", errors.New("tree journal must be outside workspace")
	}
	if err = os.MkdirAll(base, 0700); err != nil {
		return "", err
	}
	id := rand.Text()
	log, err := journal.Open(filepath.Join(base, id+".jsonl"))
	if err != nil {
		return "", err
	}
	defer log.Close()
	dir, err := os.MkdirTemp("", "skyra-tree-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	t.model = provider.Claude{Model: provider.NewClaudeModel(), Directory: dir}
	// The Plan button approves writing one new plan file. A tree run is
	// approved by the Human column.
	var extra []string
	if planning {
		extra = append(extra, capabilities.Write)
	}
	a, err := approve(p, workspace, input, human, extra...)
	if err != nil {
		return "", err
	}
	if p, a, err = load(filepath.Join(base, id), p, a); err != nil {
		return "", err
	}
	s := shell.Shell{Program: p, Machine: machine, Runtime: t, Host: t, Journal: log}
	if err = s.Drive(ctx, &run.Event{Start: &run.Start{ID: id, Input: input, Authority: a}}); err != nil {
		return "", err
	}
	if s.State.Result.Error != "" {
		return "", errors.New(s.State.Result.Error)
	}
	return s.State.Result.Value, nil
}

func (t *treeRuntime) witness() *tools.Runtime {
	return &tools.Runtime{Node: act.Entry{Directory: t.workspace}}
}
func (t *treeRuntime) Prepare(ctx context.Context, x run.Execute) (run.Expectation, error) {
	return t.witness().Prepare(ctx, x)
}
func (t *treeRuntime) Current(ctx context.Context, x run.Execute) (string, error) {
	return t.witness().Current(ctx, x)
}
func (t *treeRuntime) Success(x run.Execute) run.Observation { return t.witness().Success(x) }
