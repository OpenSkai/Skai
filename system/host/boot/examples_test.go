package boot_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"skyra/system/host/boot"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/node"
)

// The README's examples run through the same loader the CLI uses.
func TestExamples(t *testing.T) {
	for file, input := range map[string]string{
		"read.json": "done(tools.read(3).stdout)",
		"list.json": "for name in tools.ls(3).stdout.lines():\n    if name.text == \"report.txt\":\n        done(tools.head(3, name).stdout)\n",
	} {
		t.Run(file, func(t *testing.T) {
			data, err := os.ReadFile(filepath.Join("../../examples", file))
			if err != nil {
				t.Fatal(err)
			}
			p, err := boot.Load(data)
			if err != nil {
				t.Fatal(err)
			}
			dir, err := filepath.EvalSymlinks(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(filepath.Join(dir, "report.txt"), []byte("evidence\n"), 0600); err != nil {
				t.Fatal(err)
			}
			grants := p.Nodes[p.Entry].Capabilities
			a := capabilities.Authority{Workspace: dir, Allowed: grants, Human: capabilities.Approval{Workspace: dir, Program: node.Digest(p), Grants: grants, EntryInput: input}}
			w, err := boot.Open(p, boot.Config{Workspace: dir, Authority: a, Log: filepath.Join(t.TempDir(), "run.jsonl")})
			if err != nil {
				t.Fatal(err)
			}
			defer w.Close()
			if err = w.Start(context.Background(), "run", input); err != nil {
				t.Fatal(err)
			}
			if !w.State.Complete || !strings.Contains(w.State.Result.Value, "evidence") {
				t.Fatalf("%+v", w.State.Result)
			}
		})
	}
}
