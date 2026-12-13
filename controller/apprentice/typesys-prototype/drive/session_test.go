package drive

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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

func TestClaudeSessionAuthenticationFailure(t *testing.T) {
	dir := t.TempDir()
	m := NewClaudeModel()
	m.Program = filepath.Join(dir, "fake-provider")
	const script = `#!/bin/sh
case "$(cat)" in
 expired) echo '{"is_error":true,"result":"Failed to authenticate: OAuth session expired and could not be refreshed"}';exit 1;;
 stderr) echo "private details: authentication_failed" >&2;exit 1;;
 failure) echo '{"is_error":true,"result":"Not logged in"}';;
 other) echo 'private details' >&2;exit 2;;
 success) echo '{"session_id":"test","result":"Not logged in"}';;
esac
`
	if err := os.WriteFile(m.Program, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	s := ClaudeSession{Model: m, Dir: dir}
	s.Resume("test", "stable")
	for _, msg := range []string{"expired", "stderr", "failure", "other"} {
		_, err := s.Ask(context.Background(), "stable", msg)
		if err == nil || strings.Contains(err.Error(), "private") || strings.Contains(err.Error(), "claude auth login") != (msg != "other") || s.ID() != "test" {
			t.Fatal(msg, err)
		}
	}
	if reply, err := s.Ask(context.Background(), "stable", "success"); err != nil || reply != "Not logged in" {
		t.Fatal(reply, err)
	}
}
