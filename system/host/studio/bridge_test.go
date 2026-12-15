package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"skyra/system/kernel/journal"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func fakeCLI(t *testing.T, script string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":/usr/bin:/bin")
	for _, key := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL", "CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY"} {
		t.Setenv(key, "")
	}
}

func TestBridge(t *testing.T) {
	dir, base := t.TempDir(), t.TempDir()
	fakeCLI(t, `cat >/dev/null
echo '{"session_id":"offline","result":"{\"message\":\"hello\"}"}'
`)
	req := Request{Protocol: 2, Op: "open", Session: "c1505bf7-2cbc-42b4-bd3e-953c97760962", Text: "hi", Definition: Definition{Mode: "think", Node: node.Node{Directory: dir, Goal: "hi", Executables: []string{"cat"}}, Human: []string{"cat"}}}
	serve := func() (string, error) {
		var out bytes.Buffer
		b := Bridge{Version: "test", Base: base}
		err := b.Serve(context.Background(), strings.NewReader(encode(req)), &out)
		return out.String(), err
	}
	if text, err := serve(); !errors.Is(err, io.EOF) || !strings.Contains(text, `"text":"hello"`) {
		t.Fatal(text, err)
	}
	name := filepath.Join(base, req.Session, "run.jsonl")
	before, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	req.Resume = true
	fakeCLI(t, "exit 1")
	if text, err := serve(); !errors.Is(err, io.EOF) || !strings.Contains(text, `"kind":"ready"`) || !strings.Contains(text, `"kind":"user"`) {
		t.Fatal(text, err)
	}
	after, err := os.ReadFile(name)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("restore modified journal")
	}
	req.Human = append(req.Human, "write")
	if _, err = serve(); err == nil || errors.Is(err, io.EOF) {
		t.Fatal("changed grants accepted")
	}
	req.Human = req.Human[:1]
	records := bytes.SplitAfter(before, []byte("\n"))
	var intent run.Record
	if err = json.Unmarshal(records[1], &intent); err != nil || intent.Key.Phase != run.Pending {
		t.Fatal(err)
	}
	if err = os.WriteFile(name, bytes.Join(records[:2], nil), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = serve(); !errors.Is(err, shell.ErrUnresolved) {
		t.Fatal(err)
	}
}

func TestEditorWrites(t *testing.T) {
	base, dir := filepath.Join(t.TempDir(), "System"), t.TempDir()
	req := Request{Definition: Definition{Mode: "human", Human: []string{"write"}, Node: node.Node{Goal: "save", Directory: dir, Executables: []string{"write"}}}, Text: `tools.write("note","once")`}
	b := Bridge{Base: base}
	if err := b.Serve(context.Background(), strings.NewReader(encode(req)), io.Discard); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	f, err := journal.Open(filepath.Join(b.dir, "run.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	records, err := f.Records()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) < 3 || records[1].Intent.Execute.Operation != "studio.write" || records[2].Key.Phase != run.Result {
		t.Fatal("missing write records")
	}
	if err = os.Remove(filepath.Join(dir, "note")); err != nil {
		t.Fatal(err)
	}
	if _, err = b.machine.Machine.Replay(b.machine.Program, records); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(filepath.Join(dir, "note")); !os.IsNotExist(err) {
		t.Fatal("write repeated")
	}
	req.Mode = "think"
	if _, err = req.program(); err == nil {
		t.Fatal("Think received write")
	}
}

func TestTree(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", t.TempDir())
	if err := os.Mkdir(filepath.Join(dir, "docs"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docs", "info"), []byte("record"), 0600); err != nil {
		t.Fatal(err)
	}
	fakeCLI(t, `cat >/dev/null
case "$*" in
 *'"results":["record"]'*) printf '%s\n' '{"session_id":"root","result":"done(received.results,received.goal,received.results)"}';;
 *'Read info'*) printf '%s\n' '{"session_id":"child","result":"a=tools.cat(words(received.goal,\"info\"))\ndone(a.stdout,received.goal,a.stdout)"}';;
 *) exit 1;;
esac`)
	tree := `goal: Report
directory: .
executables: [cat]
image: act
children:
 - goal: Read info
   directory: docs
   executables: [cat]
   image: act
`
	run := func(raw string) (string, error) {
		return RunTree(context.Background(), []byte(raw), dir, capabilities.Readers(), false, io.Discard)
	}
	if v, err := run(tree); err != nil || v != "record" {
		t.Fatal(v, err)
	}
	for _, bad := range []string{strings.Replace(tree, "docs", "..", 1), strings.Replace(tree, "[cat]", "[]", 1)} {
		if _, err := run(bad); err == nil {
			t.Fatal("scope widened")
		}
	}
}
