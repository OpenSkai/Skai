package main

import (
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"skyra/typesys-prototype/experiment/node"
)

func TestNativeStateReplayAndQuietGreeting(t *testing.T) {
	base := t.TempDir()
	req := request{Session: testID, Mode: "think", Text: "hi", NativeGo: true, Node: node.Node{Directory: t.TempDir(), Goal: "review", Executables: []string{"ls", "cat"}}}
	var out strings.Builder
	run := func(follow string, ask func(string, string) (string, error)) {
		t.Helper()
		raw, _ := json.Marshal(req)
		if err := serveRuntime(context.Background(), strings.NewReader(string(raw)+"\n"+follow), &out, ask, base, nil); err != io.EOF {
			t.Fatal(err)
		}
	}
	calls := 0
	run("", func(_, delta string) (string, error) {
		calls++
		if !strings.HasSuffix(delta, "runtime.native_go=true") || strings.Contains(delta, "d.verify") {
			t.Fatal(delta)
		}
		if calls == 1 {
			return `{"program":"if runtime.native_go: tools.help('context')"}`, nil
		}
		if !strings.Contains(delta, "next_offset") {
			t.Fatal(delta)
		}
		return `{"message":"hello"}`, nil
	})
	req.Resume = true
	req.NativeGo = false
	req.Text = ""
	run("{\"text\":\"continue\"}", func(_, delta string) (string, error) {
		calls++
		if !strings.Contains(delta, "hello") || strings.Contains(delta, "next_offset") || !strings.HasSuffix(delta, "runtime.native_go=false") {
			t.Fatal(delta)
		}
		return `{"message":"ok"}`, nil
	})
	if calls != 3 {
		t.Fatal(calls)
	}
}
