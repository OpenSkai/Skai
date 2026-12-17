package provider

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"skai/system/kernel/run"
)

func TestPaperTail(t *testing.T) {
	x := run.Execute{Value: "Paper for $2 at x=170 y=0\nRecent changes\n- Human pinned $2\n" + `{"Held":[{"N":2,"From":"user","Value":"a </locations>"}]}`}
	first := paperBlocks(x)
	if len(first) != 2 || first[0].Cache["ttl"] != "1h" || strings.Contains(first[0].Text, "</locations>") {
		t.Fatal(first)
	}
	x.Conversation.Context = x.Conversation.Context.Append(run.Exchange{Delta: x.Value, Reply: `{"message":"hello"}`})
	x.Value = "notice\nPaper for $4 at x=520 y=0\nPaper for $5 at x=880 y=42\nRecent changes\n- Human unpinned $2\n" + `{"Held":[{"N":4,"From":"user","Value":"one"},{"N":5,"From":"user","Value":"two"}]}`
	next := paperBlocks(x)
	if len(next) != 4 || first[0].Text != next[0].Text || next[0].Cache != nil || !strings.HasPrefix(next[2].Text, "notice\n<held") || next[2].Cache == nil || next[3].Cache != nil || strings.Contains(paperInput(x), "x=170") {
		t.Fatal(next)
	}
	if strings.Contains(paperInput(x), "Human pinned") || strings.Count(paperInput(x), "Recent changes") != 1 || !strings.Contains(next[3].Text, "Human unpinned $2") {
		t.Fatal(next)
	}
	if !strings.Contains(next[3].Text, "x=520") || !strings.Contains(next[3].Text, "x=880") {
		t.Fatal(next)
	}
	x.Conversation.Context = x.Conversation.Context.Append(run.Exchange{Delta: x.Value, Reply: `{"program":"done(1)"}`})
	x.Value = `{"End":{"Value":"1"}}`
	tool := paperBlocks(x)
	if tool[len(tool)-1].Text != next[3].Text || tool[2].Text != next[2].Text {
		t.Fatal(tool)
	}
	x.Value = `{"Held":[{"N":6,"From":"user","Value":"no location"}]}`
	if strings.Contains(paperInput(x), "Paper for $") {
		t.Fatal("stale view")
	}
}

func TestPaperStream(t *testing.T) {
	dir := t.TempDir()
	m := NewClaudeModel()
	m.Program = filepath.Join(dir, "cli")
	if err := os.WriteFile(m.Program, []byte(`#!/bin/sh
printf '%s\n' "$@" > args
cat > input
echo '{"type":"system","session_id":"other"}'
echo '{"type":"result","session_id":"new","result":"ok"}'
`), 0700); err != nil {
		t.Fatal(err)
	}
	x := run.Execute{Operation: "model", System: "stable", Value: "Paper for $9 at x=20 y=30\n{}"}
	x.Conversation.Session = run.Session{Directory: dir, ID: "old", System: x.System, Model: m.Model, Effort: m.Effort}
	for i := 0; i < 20; i++ {
		x.Conversation.Context = x.Conversation.Context.Append(run.Exchange{Delta: "{}", Reply: "hi"})
	}
	o, err := (Claude{Model: m, Directory: dir, Paper: true}).Exec(context.Background(), x)
	if err != nil || o.Session.ID != "new" || o.Outcome.Value != "ok" {
		t.Fatal(o, err)
	}
	args, err := os.ReadFile(filepath.Join(dir, "args"))
	if err != nil || strings.Contains(string(args), "--resume") || !strings.Contains(string(args), "--input-format\nstream-json") {
		t.Fatal(string(args), err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "input"))
	var req struct {
		Message struct{ Content []paperBlock }
	}
	if err != nil || json.Unmarshal(raw, &req) != nil || len(req.Message.Content) != 34 {
		t.Fatal(string(raw), err)
	}
}
