package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSwapAndRollback(t *testing.T) {
	dir := t.TempDir()
	build := func(file, label string) string {
		path := filepath.Join(dir, file)
		cmd := exec.Command("go", "build", "-ldflags", "-X main.runtimeVersion="+label, "-o", path, "../studio")
		if data, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(err, string(data))
		}
		return path
	}
	build("skyra-node", "A")
	candidate := build("candidate", "B")
	write := func(name, body string) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0700); err != nil {
			t.Fatal(err)
		}
		return path
	}
	bad := write("wrong", "#!/bin/sh\necho '{\"protocol\":1,\"version\":\"bad\"}'\n")
	mismatch := write("wrong-state", "#!/bin/sh\necho '{\"protocol\":2,\"version\":\"liar\"}'\nread request\necho '{\"kind\":\"ready\",\"state\":\""+strings.Repeat("0", 64)+"\"}'\n")
	// The stub Claude answers each Think turn with a program, then a reply.
	// The program notifies only if state from the first turn survived every
	// runtime switch, including the file read the journal answered.
	script := "#!/bin/sh\ncat > \"$STUB/delta\"\ni=$(cat \"$STUB/count\")\necho $((i+1)) > \"$STUB/count\"\ncase $i in\n"
	for i, version := range []string{"A", "B", "B", "A"} {
		src := `answer = "persistent"
observed = tools.cat(3, "evidence")`
		if i > 0 {
			src = `if answer == "persistent" and observed.stdout.text == "data":
    notify("note", "verified")`
		} else {
			src += `
notify("note", "verified")`
		}
		for j, v := range []map[string]string{{"program": src}, {"message": "ok " + version}} {
			body, _ := json.Marshal(v)
			reply, _ := json.Marshal(map[string]string{"session_id": "fake", "result": string(body)})
			script += fmt.Sprintf("%d) printf '%%s\\n' '%s';;\n", 2*i+j, reply)
		}
	}
	write("count", "0")
	write("claude", script+"*) exit 1;;\nesac\n")
	write("evidence", "data")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("STUB", dir)
	t.Setenv("PATH", dir+":/bin:/usr/bin")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	in, writer := io.Pipe()
	reader, out := io.Pipe()
	defer reader.Close()
	defer writer.Close()
	done := make(chan error, 1)
	go func() { err := serve(ctx, in, out, dir); out.CloseWithError(err); done <- err }()
	encoder, decoder := json.NewEncoder(writer), json.NewDecoder(reader)
	send := func(op, path string) {
		if err := encoder.Encode(map[string]any{"protocol": 2, "op": op, "path": path, "mode": "think", "session": "df2d5887-9974-40ef-b348-bab0c75467de", "text": "go", "human": []string{"cat", "ls"}, "node": map[string]any{"directory": dir, "goal": "test", "executables": []string{"cat", "ls"}}}); err != nil {
			t.Fatal(err)
		}
	}
	receive := func(kind, version string) {
		t.Helper()
		type line struct {
			info
			Type string
		}
		// Step status lines stream between events.
		var e line
		for e.Type = "status"; e.Type == "status" && e.Kind != kind; {
			e = line{}
			if err := decoder.Decode(&e); err != nil {
				t.Fatal(err)
			}
		}
		if e.Kind != kind || e.Version != version || kind == "reply" && !strings.HasPrefix(e.Text, "ok") {
			t.Fatal(e)
		}
	}
	send("open", "")
	receive("runtime", "A")
	receive("note", "")
	receive("reply", "")
	if err := os.Remove(filepath.Join(dir, "evidence")); err != nil {
		t.Fatal(err)
	}
	send("switch", candidate)
	receive("switched", "B")
	send("turn", "")
	receive("note", "")
	receive("reply", "")
	send("switch", bad)
	receive("switch_failed", "B")
	send("switch", mismatch)
	receive("switch_failed", "B")
	send("turn", "")
	receive("note", "")
	receive("reply", "")
	if err := os.Remove(filepath.Join(dir, "skyra-node")); err != nil {
		t.Fatal(err)
	}
	send("rollback", "")
	receive("switched", "A")
	send("turn", "")
	receive("note", "")
	receive("reply", "")
	writer.Close()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	count, err := os.ReadFile(filepath.Join(dir, "count"))
	if err != nil || !bytes.Equal(count, []byte("8\n")) {
		t.Fatal("unexpected model call", string(count), err)
	}
}
