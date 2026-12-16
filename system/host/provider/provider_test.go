package provider

import (
	"context"
	"os"
	"path/filepath"
	"skyra/system/kernel/run"
	"strings"
	"testing"
)

func TestClaude(t *testing.T) {
	for _, v := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY"} {
		t.Setenv(v, "")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	m := NewClaudeModel()
	m.Program = filepath.Join(t.TempDir(), "cli")
	if err = os.WriteFile(m.Program, []byte(`#!/bin/sh
pwd > cwd
printf '%s\n' "$@" > args
cat > input
test -s input || exit 1
echo '{"session_id":"abc","result":"ok"}'
`), 0700); err != nil {
		t.Fatal(err)
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	x := run.Execute{Operation: "model", System: "stable", Value: "first"}
	for i, delta := range []string{"first", "tool observation", "{}", "new prompt", "uncertain"} {
		x.Value = delta
		if i == 3 {
			x.System = "changed"
		}
		if i == 4 {
			x.Conversation.Session = run.Session{}
		}
		o, err := (Claude{Model: m, Directory: dir}).Exec(context.Background(), x)
		if err != nil {
			t.Fatal(err)
		}
		args := read("args")
		if strings.TrimSpace(read("cwd")) != dir || strings.Contains(args, "--resume\nabc") != (i == 1 || i == 2) || !strings.Contains(args, "--system-prompt\n"+x.System+"\n") {
			t.Fatal(args)
		}
		input := read("input")
		if i < 2 && input != delta {
			t.Fatal(input)
		}
		// The resumed turn and both reconstructed histories must explain
		// the empty observation without inventing a new user message.
		if i >= 2 && !strings.Contains(input, "<state>\nNo new observations.") {
			t.Fatal(input)
		}
		if i >= 3 && !strings.Contains(input, "tool observation") {
			t.Fatal(input)
		}
		x.Conversation.Session = o.Session
		x.Conversation.Context = x.Conversation.Context.Append(run.Exchange{Delta: delta, Reply: o.Outcome.Value})
		x.Conversation.Length++
	}
}
