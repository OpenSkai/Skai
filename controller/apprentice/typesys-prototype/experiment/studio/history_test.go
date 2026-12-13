package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"skyra/typesys-prototype/act"
	"skyra/typesys-prototype/drive"
	think "skyra/typesys-prototype/experiment/78-think"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	previous "skyra/typesys-prototype/experiment/84-human-capabilities"
	firstwrites "skyra/typesys-prototype/experiment/85-first-writes/think"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

const testID = "f1294f7a-4d6f-4170-b305-e92705db9977"

func TestRestart(t *testing.T) {
	base := t.TempDir()
	root := t.TempDir()
	path := filepath.Join(root, "sub")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	n := node.Node{Goal: "inspect", Directory: root, Executables: []string{"ls", "pwd"}}
	req := request{Mode: "think", Session: testID, Node: n, Text: "inspect"}
	var transcript strings.Builder
	run := func(follow string, provider *drive.ClaudeSession, ask think.Ask) error {
		t.Helper()
		input, _ := json.Marshal(req)
		transcript.Reset()
		return serveRuntime(context.Background(), strings.NewReader(string(input)+"\n"+follow), &transcript, ask, base, provider)
	}
	provider := new(drive.ClaudeSession)
	asks := 0
	err := run("", provider, func(system, delta string) (string, error) {
		provider.Resume("committed", system)
		asks++
		if asks == 1 {
			return `{"program":"r=tools.ls()\nfolder=r.stdout[0]\ncd(folder)\nnotify(\"note\",\"inspected\",r)"}`, nil
		}
		return `{"message":"saved"}`, nil
	})
	if err != io.EOF || asks != 2 {
		t.Fatal(err, asks)
	}
	req.Resume = true
	req.Text = ""
	// Remove the entire workspace. Replay must have no dependency on it.
	if err = os.Rename(root, root+"-offline"); err != nil {
		t.Fatal(err)
	}
	offline := func(string, string) (string, error) { t.Fatal("live provider during replay"); return "", nil }
	restored := new(drive.ClaudeSession)
	if err = run("", restored, offline); err != io.EOF {
		t.Fatal(err)
	}
	if restored.ID() != "committed" || provider.Dir != restored.Dir || !strings.Contains(transcript.String(), `"ref":"$4"`) || !strings.Contains(transcript.String(), `"kind":"ready"`) {
		t.Fatal(transcript.String())
	}
	if err = os.Rename(root+"-offline", root); err != nil {
		t.Fatal(err)
	}
	asks = 0
	err = run(`{"text":"continue"}`, new(drive.ClaudeSession), func(_, delta string) (string, error) {
		asks++
		if asks == 1 {
			if !strings.Contains(delta, path) || strings.Contains(delta, "historical exchanges") {
				t.Fatal(delta)
			}
			return `{"program":"if folder.text != 'sub' or held(4).stdout[0].text != folder.text:\n    fail('lost state')\ntools.pwd()"}`, nil
		}
		if !strings.Contains(delta, `"argv":["pwd"]`) || !strings.Contains(delta, path) {
			t.Fatal(delta)
		}
		return "", errors.New("interrupted")
	})
	if err == nil || err.Error() != "interrupted" {
		t.Fatal(err)
	}
	err = run(`{"text":"retry"}`, new(drive.ClaudeSession), func(_, delta string) (string, error) {
		if !strings.Contains(delta, "historical exchanges") || !strings.Contains(delta, "saved") || strings.Contains(delta, "interrupted") {
			t.Fatal(delta)
		}
		return `{"message":"resumed"}`, nil
	})
	if err != io.EOF {
		t.Fatal(err)
	}
	if err = run("", new(drive.ClaudeSession), offline); err != io.EOF || !strings.Contains(transcript.String(), "resumed") {
		t.Fatal(err)
	}
	s, err := openStore(base, testID)
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Turns) != 2 {
		t.Fatal(len(s.Turns))
	}
	s.Turns[0].Calls[0].Request.Argv[0] = "cat"
	if err = s.save(); err != nil {
		t.Fatal(err)
	}
	s.lock.Close()
	if err = run("", new(drive.ClaudeSession), offline); err == nil || !strings.Contains(err.Error(), "diverged") {
		t.Fatal(err)
	}
}

func TestResumeAcrossContextRules(t *testing.T) {
	base := t.TempDir()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "note.md"), []byte("read after upgrade"), 0600); err != nil {
		t.Fatal(err)
	}
	n := node.Node{Goal: "read", Directory: root, Executables: []string{"cat"}}
	old, err := think.Boot(n)
	if err != nil {
		t.Fatal(err)
	}
	record := turnRecord{User: "read"}
	record.Reply, err = old.TurnWithStatus(record.User, func(_, delta string) (string, error) {
		raw := `{"message":"old"}`
		if len(record.Exchanges) == 0 {
			raw = `{"program":"filename = \"note.md\"\ntools.cat(filename)"}`
		}
		record.Exchanges = append(record.Exchanges, exchange{Delta: delta, Response: raw})
		return raw, nil
	}, func(node.Exec) node.Observation { t.Fatal("old context allowed literal"); return node.Observation{} }, &act.Notifications{})
	if err != nil {
		t.Fatal(err)
	}
	s, err := openStore(base, testID)
	if err != nil {
		t.Fatal(err)
	}
	s.history = history{Version: 1, Node: n, System: old.System(), Turns: []turnRecord{record}}
	if err = s.save(); err != nil {
		t.Fatal(err)
	}
	s.lock.Close()
	input, _ := json.Marshal(request{Mode: "think", Node: n, Resume: true, Session: testID})
	count := 0
	ask := func(_, delta string) (string, error) {
		count++
		switch count {
		case 1:
			return `{"program":"tools.cat(filename)"}`, nil
		case 2:
			if !strings.Contains(delta, "read after upgrade") || !strings.Contains(delta, `"authored"`) {
				t.Fatal(delta)
			}
			return `{"message":"new"}`, nil
		default:
			t.Fatal("live ask on replay")
			return "", nil
		}
	}
	for _, follow := range []string{`{"text":"again"}`, ""} {
		err = serveRuntime(context.Background(), strings.NewReader(string(input)+"\n"+follow), io.Discard, ask, base, nil)
		if err != io.EOF || count != 2 {
			t.Fatal(err, count)
		}
	}
}

func TestRestoreCatalogBeforeWrites(t *testing.T) {
	n := node.Node{Goal: "inspect", Directory: t.TempDir(), Executables: []string{"ls"}}
	h, err := capabilities.New([]string{"ls", "cat"})
	if err != nil {
		t.Fatal(err)
	}
	prior, err := previous.Boot(n, h)
	if err != nil {
		t.Fatal(err)
	}
	record := turnRecord{User: "inspect", ImageSHA256: prior.ImageSHA256(), Reply: "ready"}
	_, err = prior.Run(record.User, images.Driver{
		Ask: func(_, delta string) (string, error) {
			reply := `{"message":"ready"}`
			if len(record.Exchanges) == 0 {
				reply = `{"program":"caps=tools.capabilities()"}`
			}
			record.Exchanges = append(record.Exchanges, exchange{Delta: delta, Response: reply})
			return reply, nil
		},
		Exec: func(e node.Exec) node.Observation {
			o := h.Exec(e)
			record.Calls = append(record.Calls, call{e, o})
			return o
		}})
	if err != nil {
		t.Fatal(err)
	}
	current, err := firstwrites.Boot(n, h)
	if err != nil {
		t.Fatal(err)
	}
	history := history{Version: 2, Node: n, Human: h.Names(), Turns: []turnRecord{record}}
	if err = history.replay(current, false); err != nil {
		t.Fatal(err)
	}
}

func TestFocusJudgeAndReplay(t *testing.T) {
	root, base := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "focus"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "focus", "demo.go"), []byte("package demo\n// Restore recovers a file.\nfunc Restore(){}"), 0644); err != nil {
		t.Fatal(err)
	}
	cli := filepath.Join(base, "claude")
	stub := `#!/bin/sh
set -eu
case "$PWD" in */skyra-judge-*) ;; *) exit 1;; esac
for arg in "$@"; do
  if [ "$arg" = --resume ]; then exit 1; fi
  if [ "$arg" = --tools ]; then tools=check; continue; fi
  if [ "${tools:-}" = check ]; then [ -z "$arg" ]; tools=empty; fi
done
[ "$tools" = empty ]
[ "$(cat)" = '{"context":"Restore recovers a file.","goal":"File recovery?"}' ]
echo '{"session_id":"independent","result":"{\\"verdict\\":\\"satisfied\\",\\"evidence\\":\\"recovers a file\\"}"}'
`
	if err := os.WriteFile(cli, []byte(stub), 0755); err != nil {
		t.Fatal(err)
	}
	model := drive.NewClaudeModel()
	model.Program = cli
	n := node.Node{Directory: root, Goal: "review", Executables: []string{"ls", "cat"}}
	req := request{Mode: "think", Session: testID, Text: "private conversation", Node: n, Focus: "focus"}
	count := 0
	ask := func(system, delta string) (string, error) {
		count++
		if !strings.Contains(delta, `focus="focus"`) || strings.Contains(delta, "recovers a file") {
			t.Fatal(delta)
		}
		if count == 1 {
			return `{"program":"r=tools.tree()\nfor n in r.nodes:\n    if n.name.text=='Restore':\n        v=judge(n.intent,goal='File recovery?')"}`, nil
		}
		if !strings.Contains(delta, `"verdict":"satisfied"`) {
			t.Fatal(delta)
		}
		return `{"message":"ready"}`, nil
	}
	run := func() {
		input, _ := json.Marshal(req)
		var out strings.Builder
		err := serveRuntime(context.Background(), strings.NewReader(string(input)+"\n"), &out, ask, base, &drive.ClaudeSession{Model: model})
		if err != io.EOF || count != 2 || !strings.Contains(out.String(), "recovers a file") {
			t.Fatal(err, count, out.String())
		}
	}
	run()
	if err := os.Remove(cli); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(root, "focus", "demo.go")); err != nil {
		t.Fatal(err)
	}
	req.Resume = true
	req.Focus = ""
	req.Text = ""
	run()
}
