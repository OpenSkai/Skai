package drive

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestClaudeSessionResume(t *testing.T) {
	for _, key := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY"} {
		t.Setenv(key, "")
	}
	dir := t.TempDir()
	m := NewClaudeModel()
	m.Program = filepath.Join(dir, "fake-provider")
	script := `#!/bin/sh
set -eu
resume=none
tools=enabled
while [ "$#" -gt 0 ]; do
 case "$1" in
  --resume) shift; resume=$1;;
  --tools) shift; tools=$1;;
  --system-prompt) shift; test "$1" = stable;;
 esac
 shift
done
test -z "$tools"
id=session1
case "$(cat)" in
 first) test "$resume" = none;;
 second) test "$resume" = session1;;
 changed) id=session2;;
 *) exit 1;;
esac
printf '{"session_id":"%s","result":"ok"}' "$id"
`
	if err := os.WriteFile(m.Program, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	s := ClaudeSession{Model: m, Dir: dir}
	for _, text := range []string{"first", "second"} {
		if reply, err := s.Ask(context.Background(), "stable", text); err != nil || reply != "ok" {
			t.Fatal(reply, err)
		}
	}
	if _, err := s.Ask(context.Background(), "other", "second"); err == nil {
		t.Fatal("accepted a new prefix")
	}
	if _, err := s.Ask(context.Background(), "stable", "changed"); err == nil {
		t.Fatal("accepted another session")
	}
}
