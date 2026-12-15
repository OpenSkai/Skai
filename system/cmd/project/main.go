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
	"slices"
	"strings"
	"unicode/utf8"

	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/journal"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
	"skyra/system/runtime/executables/studio"
)

func execute(ctx context.Context, args []string, in io.Reader, out io.Writer) error {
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
	svc := studio.ProjectService{Directory: dir, Operation: op}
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
	rights := []string{"project." + op}
	files := []string{"list", "read"}
	if !query {
		files = append(files, "edit", "mkdir", "write")
	}
	image := node.Pin(fmt.Sprintf("def main(input):\n    return exec(%q,3,input)\n", rights[0]))
	n := node.Node{Revision: "1", Image: "plan", Directory: ".", Intent: "revision", Capabilities: append(slices.Clone(rights), files...), Bindings: []handles.Binding{{FD: 3, Path: ".", Rights: files}}}
	p := node.Program{Revision: "plan-1", Root: "plan", Entry: "plan", Nodes: map[string]node.Node{"plan": n}, Intents: map[string]string{"revision": svc.Revision}, Images: map[string]node.Image{"plan": image}, Limits: node.Limits{Processes: 1, Frames: 1, Messages: 1, Steps: 1000, Bytes: maxBytes}}
	a := capabilities.Authority{Workspace: dir, Allowed: n.Capabilities, Human: capabilities.Approval{Workspace: dir, EntryInput: input, Grants: n.Capabilities, Program: node.Digest(p)}}
	s := shell.Shell{Program: p, Journal: log, Runtime: svc}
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
