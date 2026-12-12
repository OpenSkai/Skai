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

	"skyra/typesys-prototype/drive"
	think "skyra/typesys-prototype/experiment/78-think"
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
