// Command project translates an explicit Plan action into one scoped run.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"skyra/system"
	"slices"
	"strings"
	"unicode/utf8"

	"skyra/system/host/boot"
	"skyra/system/host/provider"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/journal"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
	"skyra/system/runtime/executables/studio"
)

func execute(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
	if len(args) > 0 && args[0] == "resume" {
		return resume(ctx, args, out)
	}
	if len(args) < 2 || len(args) > 3 {
		return errors.New("expected ACTION DIRECTORY [REVISION]")
	}
	op := args[0]
	query := slices.Contains([]string{"scan", "show", "source", "candidates"}, op)
	if !query && !slices.Contains(strings.Fields("import save intent decide reverify reconstruct verify build apply"), op) {
		return errors.New("unsupported project operation")
	}
	dir, err := filepath.Abs(args[1])
	if err != nil {
		return err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	model := provider.Claude{Model: provider.NewClaudeModel()}
	svc := studio.ProjectService{Directory: dir, Operation: op, Ask: func(system, input string) (string, error) { return model.Isolated(ctx, system, input) }}
	if len(args) == 3 {
		svc.Revision = args[2]
	}
	const maxBytes = 128 << 20
	input := ""
	if !slices.Contains([]string{"scan", "import", "show", "candidates"}, op) {
		data, err := io.ReadAll(io.LimitReader(in, maxBytes+1))
		if err != nil {
			return err
		}
		if len(data) > maxBytes || !utf8.Valid(data) {
			return errors.New("expected bounded UTF-8 project input")
		}
		input = string(data)
	}
	id := rand.Text()
	base, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	path := filepath.Join(base, "Skyra Studio", "Plan")
	if rel, e := filepath.Rel(dir, path); e != nil || filepath.IsLocal(rel) {
		return errors.New("Plan journal must be outside workspace")
	}
	if err = os.MkdirAll(path, 0700); err != nil {
		return err
	}
	file := filepath.Join(path, id+".jsonl")
	log, err := journal.Open(file)
	if err != nil {
		return err
	}
	defer log.Close()
	// The operation declares the descriptor rights and capabilities it needs
	// in the kernel's table. The button press approves exactly this action.
	name := "plan." + op
	need, _ := capabilities.Lookup(name)
	image := planImage(op)
	n := node.Node{Revision: "1", Image: "plan", Directory: ".", Intent: "revision", Capabilities: append(slices.Clone(need.Rights), need.Capabilities...), Bindings: []handles.Binding{{FD: 3, Path: ".", Rights: need.Rights}}}
	p := node.Program{Revision: "plan-3/" + pins.Review, Root: "plan", Entry: "plan", Nodes: map[string]node.Node{"plan": n}, Intents: map[string]string{"revision": svc.Revision}, Images: map[string]node.Image{"plan": image}, Limits: node.Limits{Processes: 1, Frames: 4096, Messages: 1, Steps: 1000, Bytes: maxBytes}}
	a := capabilities.Authority{Workspace: dir, Allowed: n.Capabilities, Human: capabilities.Approval{Workspace: dir, EntryInput: input, Grants: n.Capabilities, Program: node.Digest(p)}}
	// Write the program and approval to host state and start from what the
	// system loader reads back.
	approved := filepath.Join(path, id)
	if err = boot.WriteApproved(approved, p, a); err != nil {
		return err
	}
	if query {
		defer os.RemoveAll(approved)
	}
	if p, a, err = boot.Approved(approved); err != nil {
		return err
	}
	s := shell.Shell{Program: p, Machine: run.Machine{Cache: run.NewCache()}, Journal: log, Runtime: svc}
	defer s.Machine.Cache.Close()
	if err = s.Drive(ctx, &run.Event{Start: &run.Start{ID: id, Authority: a, Input: input}}); err != nil {
		return fmt.Errorf("Plan journal %s: %w", file, err)
	}
	if query {
		defer os.Remove(file)
	}
	if s.State.Result.Error != "" {
		return errors.New(s.State.Result.Error)
	}
	_, err = io.WriteString(out, s.State.Result.Value)
	return err
}
func main() {
	if err := execute(context.Background(), os.Args[1:], os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
