package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"skyra/system/host/boot"
	"skyra/system/kernel/journal"
	knode "skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"

	"skyra/system/image/studio/act"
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
	req := Request{Protocol: 2, Op: "open", Session: "c1505bf7-2cbc-42b4-bd3e-953c97760962", Text: "hi", Definition: Definition{Mode: "think", Node: act.Entry{Directory: dir, Goal: "hi", Executables: []string{"cat"}}, Human: []string{"cat"}}}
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
	req.Recover = true
	fakeCLI(t, `cat >/dev/null
echo '{"session_id":"offline","result":"{\"message\":\"recovered\"}"}'
`)
	if text, err := serve(); !errors.Is(err, io.EOF) || !strings.Contains(text, "recovered") || !strings.Contains(text, `"kind":"ready"`) {
		t.Fatal(text, err)
	}
}

func TestEditorWrites(t *testing.T) {
	base, dir := filepath.Join(t.TempDir(), "System"), t.TempDir()
	req := Request{Definition: Definition{Mode: "human", Human: []string{"write"}, Node: act.Entry{Goal: "save", Directory: dir, Executables: []string{"write"}}}, Text: `tools.write("note","once")`}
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
	if len(records) < 3 || records[1].Intent.Execute.Operation != "write" || records[1].Intent.Execute.Path != "note" || records[2].Key.Phase != run.Result {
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
		return RunTree(context.Background(), []byte(raw), dir, Readers(), false, io.Discard)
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

// The projection names each file by descriptor and path. The journal
// records the resolved workspace path, cd goes through the kernel, and an
// operand that leaves the descriptor is denied by the core.
func TestProjectedPaths(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "a.txt"), []byte("alpha\n"), 0600); err != nil {
		t.Fatal(err)
	}
	base := filepath.Join(t.TempDir(), "System")
	// mkdir makes the editor durable, so its journal stays for inspection.
	human := []string{"cat", "ls", "mkdir"}
	src := `cd("sub")
a = tools.cat("a.txt")
b = tools.cat("../../outside")
done(a.stdout, received.goal, a.stdout)`
	req := Request{Definition: Definition{Mode: "human", Human: human, Node: act.Entry{Goal: "check", Directory: dir, Executables: human}}, Text: src}
	b := Bridge{Base: base}
	var out bytes.Buffer
	if err := b.Serve(context.Background(), strings.NewReader(encode(req)), &out); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	h := b.machine.State.Frames[1].History.All()
	var got []string
	for _, ex := range h {
		got = append(got, ex.Request.Op+" "+ex.Request.Path+" "+ex.Outcome.Error)
	}
	want := []string{"cd sub ", "cat sub/a.txt ", "cat ../outside path \"../outside\" escapes its descriptor"}
	for i, w := range want {
		if i >= len(got) || got[i] != w {
			t.Fatalf("history %q, want prefix %q", got, want)
		}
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
	var paths []string
	for _, r := range records {
		if r.Intent != nil && r.Intent.Execute != nil {
			paths = append(paths, r.Intent.Execute.Operation+" "+r.Intent.Execute.Path)
		}
	}
	if strings.Join(paths, ",") != "cd sub,cat sub/a.txt" {
		t.Fatalf("journal paths %q", paths)
	}
	if !strings.Contains(out.String(), "alpha") {
		t.Fatal(out.String())
	}
}

// Studio writes the program and an approval derived from the Human column
// to its host state directory and starts from the loader's copy. A node
// asking for a right the Human did not enable fails the kernel entry check.
func TestApprovalFromHumanColumn(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(t.TempDir(), "System")
	req := Request{Definition: Definition{Mode: "human", Human: []string{"cat", "write"}, Node: act.Entry{Goal: "save", Directory: dir, Executables: []string{"write"}}}, Text: `tools.write("note","once")`}
	b := Bridge{Base: base}
	if err := b.Serve(context.Background(), strings.NewReader(encode(req)), io.Discard); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	p, a, err := boot.Approved(b.dir)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(a.Human.Grants, " ") != "capabilities create help model native_go notify read reply write" || knode.Digest(p) != b.machine.State.Program {
		t.Fatalf("%v", a.Human.Grants)
	}
	if !boot.Outside(dir, b.dir) {
		t.Fatal("approval stored in the workspace")
	}
	// The approval is not replaced. A different Human column needs a new run.
	other := a
	other.Human.Grants = append(other.Human.Grants, "edit")
	if err = boot.WriteApproved(b.dir, p, other); err == nil {
		t.Fatal("replaced an approval")
	}
	// A program asking for edit under an approval without it is refused.
	def := Definition{Mode: "human", Human: []string{"edit"}, Node: act.Entry{Goal: "x", Directory: dir, Executables: []string{"edit"}}}
	p, err = def.program()
	if err != nil {
		t.Fatal(err)
	}
	a, err = approve(p, dir, "in", []string{"cat"})
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err = run.Step(p, run.Run{}, run.Event{Start: &run.Start{ID: "r", Input: "in", Authority: a}}); err == nil || !strings.Contains(err.Error(), "unapproved capability") {
		t.Fatal(err)
	}
	// Think never binds write, even when the Human enabled it.
	def.Mode = "think"
	if _, err = def.program(); err == nil {
		t.Fatal("Think received edit")
	}
}

// Think's tools are kernel-checked operations on its read-only descriptor.
// A composite tool names the descriptor root; a file tool names its path.
func TestThinkProjection(t *testing.T) {
	dir, base := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("alpha\n"), 0600); err != nil {
		t.Fatal(err)
	}
	replies := t.TempDir()
	program := encode(map[string]string{"program": "c = tools.capabilities()\nr = tools.cat(\"a.txt\")"})
	for name, result := range map[string]string{"first": program, "next": `{"message":"read it"}`} {
		line := encode(map[string]string{"session_id": "offline", "result": result}) + "\n"
		if err := os.WriteFile(filepath.Join(replies, name), []byte(line), 0600); err != nil {
			t.Fatal(err)
		}
	}
	fakeCLI(t, `cat >/dev/null
cd '`+replies+`'
if [ -f used ]; then cat next; else touch used; cat first; fi
`)
	req := Request{Protocol: 2, Op: "open", Session: "0b0f3c55-1d1c-4f57-9f0e-7a7e1f8f7c11", Text: "read a.txt", Definition: Definition{Mode: "think", Node: act.Entry{Directory: dir, Goal: "read", Executables: []string{"cat", "ls"}}, Human: []string{"cat", "ls", "write"}}}
	var out bytes.Buffer
	b := Bridge{Version: "test", Base: base}
	if err := b.Serve(context.Background(), strings.NewReader(encode(req)), &out); !errors.Is(err, io.EOF) {
		t.Fatal(err, out.String())
	}
	var ops []string
	for _, ex := range b.machine.State.Frames[1].History.All() {
		if ex.Request.Op != "model" && ex.Request.Op != "notify" {
			ops = append(ops, fmt.Sprintf("%s fd=%d path=%q err=%q", ex.Request.Op, ex.Request.FD, ex.Request.Path, ex.Outcome.Error))
		}
	}
	want := []string{`capabilities fd=0 path="" err=""`, `cat fd=3 path="a.txt" err=""`}
	if len(ops) < 2 || ops[0] != want[0] || ops[1] != want[1] {
		t.Fatalf("%q\n%s", ops, out.String())
	}
	n := b.machine.Program.Nodes["think"]
	if len(n.Bindings) != 1 || strings.Join(n.Bindings[0].Rights, " ") != "read list" {
		t.Fatalf("Think descriptor %+v", n.Bindings)
	}
	if !strings.Contains(out.String(), "read it") {
		t.Fatal(out.String())
	}
}

func TestEditorRecoveryCard(t *testing.T) {
	for _, choice := range []run.Decision{run.Keep, run.Abandon} {
		t.Run(string(choice), func(t *testing.T) { testEditorDecision(t, choice) })
	}
}

func testEditorDecision(t *testing.T, choice run.Decision) {
	base, dir := filepath.Join(t.TempDir(), "System"), t.TempDir()
	req := Request{Session: "a1505bf7-2cbc-42b4-bd3e-953c97760962", Definition: Definition{Mode: "human", Human: []string{"write"}, Node: act.Entry{Goal: "save", Directory: dir, Executables: []string{"write"}}}, Text: `tools.write("note","once")`}
	b := Bridge{Base: base}
	if err := b.Serve(context.Background(), strings.NewReader(encode(req)), io.Discard); !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	name := filepath.Join(b.dir, "run.jsonl")
	raw, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	lines := bytes.SplitAfter(raw, []byte("\n"))
	if err = os.WriteFile(name, bytes.Join(lines[:4], nil), 0600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "note")
	if err = os.WriteFile(file, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	req.Resume = true
	req.Recover = true
	waiting := Bridge{Base: base}
	if err := waiting.Serve(context.Background(), strings.NewReader(encode(req)), io.Discard); !errors.Is(err, io.EOF) || waiting.EditorTerminal() {
		t.Fatal("interrupted decision must remain recoverable", err)
	}
	input := encode(req) + "\n" + encode(Request{Op: "resolve", Protocol: 2, Transaction: 4, Choice: choice})
	var out bytes.Buffer
	restored := Bridge{Base: base}
	err = restored.Serve(context.Background(), strings.NewReader(input), &out)
	if choice == run.Abandon {
		if err == nil || !strings.Contains(err.Error(), "frame abandoned") || !restored.EditorTerminal() {
			t.Fatal("abandonment should clear the recovery marker", err)
		}
	} else if !errors.Is(err, io.EOF) {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), `"kind":"recovery"`) || !strings.Contains(out.String(), knode.Hash("outside")) {
		t.Fatal(err, out.String())
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != "outside" {
		t.Fatal(err, string(data))
	}
}

func TestEditorTerminalFailure(t *testing.T) {
	dir := t.TempDir()
	req := Request{Session: "a1505bf7-2cbc-42b4-bd3e-953c97760962", Definition: Definition{Mode: "human", Human: []string{"write"}, Node: act.Entry{Goal: "save", Directory: dir, Executables: []string{"write"}}}, Text: "invalid("}
	b := Bridge{Base: filepath.Join(t.TempDir(), "System")}
	err := b.Serve(context.Background(), strings.NewReader(encode(req)), io.Discard)
	if err == nil || errors.Is(err, io.EOF) || !b.machine.State.Complete || !b.EditorTerminal() {
		t.Fatal(err, b.machine.State.Result)
	}
}
