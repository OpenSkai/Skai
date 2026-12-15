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
	"slices"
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
	plan "skyra/typesys-prototype/experiment/80-plan-from-spec"
	writes "skyra/typesys-prototype/experiment/85-first-writes"
	grants "skyra/typesys-prototype/experiment/capabilities"
	library "skyra/typesys-prototype/experiment/node"
)

//go:embed tree_act.star
var treeAct string

//go:embed tree_think.star
var treeThink string

type treeSlot struct {
	Node     library.Node
	FD       int
	Children []string
}
type treeRuntime struct {
	model     provider.Claude
	roots     map[int]*writes.Shell
	receipts  io.Writer
	human     grants.Human
	workspace string
}

func (t *treeRuntime) Exec(ctx context.Context, x run.Execute) (run.Observation, error) {
	var out run.Observation
	switch x.Operation {
	case "model":
		turn, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		return t.model.Exec(turn, x)
	case "planner.save":
		tree, err := plan.Load([]byte(x.Value))
		if err != nil {
			return out, err
		}
		if err = t.human.Check(tree.Executables); err != nil {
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
	}
	var c tools.Call
	if err := json.Unmarshal([]byte(x.Value), &c); err != nil {
		return out, err
	}
	workspace := t.roots[x.FD]
	if workspace == nil || len(c.Exec.Argv) == 0 || x.Operation != "studio."+c.Exec.Argv[0] {
		return out, errors.New("unbound tree request")
	}
	obs := workspace.Exec(c.Exec)
	if obs.Exit == 0 && writes.IsWrite(c.Exec.Argv[0]) {
		fmt.Fprintf(t.receipts, "Changed in %q\n%s", x.Path, obs.Stdout)
	}
	out.Outcome.Value = encode(obs)
	return out, nil
}

// Build a synchronous route for each validated YAML edge. Open every root
// under its parent's real directory before the first model or tool call.
func (t *treeRuntime) add(p *node.Program, tree plan.Tree, parent *os.Root, parentDir, parentID string) error {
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
	n := writes.Local(tree.Node)
	n.Directory = filepath.Join(t.workspace, dir)
	fd := 3 + len(t.roots)
	id := fmt.Sprintf("node-%d", fd)
	w, err := writes.OpenAt(root, n)
	if err != nil {
		return err
	}
	t.roots[fd] = w
	rights := []string{"studio.cd"}
	for _, name := range n.Executables {
		rights = append(rights, "studio."+name)
	}
	caps := append(slices.Clone(rights), "model", "notify")
	if n.Image == "think" {
		caps = append(caps, "create")
	}
	p.Nodes[id] = node.Node{Name: n.Goal, Parent: parentID, Revision: "1", Image: n.Image, Intent: id, Directory: dir, Capabilities: append(caps, descriptorRights(n.Executables)...), Bindings: []handles.Binding{{FD: fd, Path: dir, Rights: descriptorRights(n.Executables)}}}
	slot := treeSlot{Node: n, FD: fd}
	for _, child := range tree.Children {
		childID := fmt.Sprintf("node-%d", 3+len(t.roots))
		slot.Children = append(slot.Children, childID)
		p.Routes = append(p.Routes, node.Invocation{From: id, To: childID, Wait: true})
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

func RunTree(ctx context.Context, raw []byte, workspace string, h grants.Human, planning bool, receipts io.Writer) (string, error) {
	workspace, err := filepath.Abs(workspace)
	if err != nil {
		return "", err
	}
	workspace, err = filepath.EvalSymlinks(workspace)
	if err != nil {
		return "", err
	}
	t := &treeRuntime{workspace: workspace, roots: map[int]*writes.Shell{}, receipts: receipts, human: h}
	defer func() {
		for _, w := range t.roots {
			w.Close()
		}
	}()
	p := node.Program{Revision: "yaml-1", Root: "node-3", Entry: "node-3", Nodes: map[string]node.Node{}, Intents: map[string]string{}, Images: map[string]node.Image{"think": node.Pin(treeThink), "act": node.Pin(treeAct)}, Limits: node.Limits{Frames: 4096, Processes: 1, Messages: 1, Steps: 1000000, Bytes: 64 << 20}}
	var machine run.Machine
	input := ""
	if planning {
		if strings.TrimSpace(string(raw)) == "" {
			return "", errors.New("empty spec.md")
		}
		input = string(raw)
		p.Intents[p.Entry] = strings.TrimSuffix(plan.Prompt(), strings.Join(grants.Readers().Names(), " ")) + strings.Join(h.Names(), " ")
		p.Images["planner"] = node.Pin("def main(spec):\n    return exec('planner.save', 3, exec('model', value=spec, system=intent))\n")
		p.Nodes[p.Entry] = node.Node{Revision: "1", Image: "planner", Intent: p.Entry, Directory: ".", Capabilities: []string{"model", "planner.save", "write"}, Bindings: []handles.Binding{{FD: 3, Path: ".", Rights: []string{"write"}}}}
	} else {
		tree, err := plan.Load(raw)
		if err != nil {
			return "", err
		}
		if err = h.Check(tree.Executables); err != nil {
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
		machine.Interpreter = Definition{Mode: "tree", Human: h.Names()}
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
	allowed := append([]string{"model", "notify", "create", "studio.cd", "write"}, descriptorRights(h.Names())...)
	for _, name := range h.Names() {
		allowed = append(allowed, "studio."+name)
	}
	if planning {
		allowed = append(allowed, "planner.save")
	}
	a := capabilities.Authority{Workspace: workspace, Allowed: allowed, Human: capabilities.Approval{Workspace: workspace, Program: node.Digest(p), Grants: allowed, EntryInput: input}}
	s := shell.Shell{Program: p, Machine: machine, Runtime: t, Host: t, Journal: log}
	if err = s.Drive(ctx, &run.Event{Start: &run.Start{ID: id, Input: input, Authority: a}}); err != nil {
		return "", err
	}
	if s.State.Result.Error != "" {
		return "", errors.New(s.State.Result.Error)
	}
	return s.State.Result.Value, nil
}
