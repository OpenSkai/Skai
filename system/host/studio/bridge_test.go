package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	protocol "skyra/system/host/lease"
	"skyra/system/kernel/run"
)

// model replays scripted replies to Think's model requests in order.
type model struct {
	mu      sync.Mutex
	replies []string
	calls   int
}

func (m *model) Exec(_ context.Context, x run.Execute) (run.Observation, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var o run.Observation
	o.Outcome.Value = m.replies[m.calls]
	m.calls++
	return o, nil
}

const session = "0f8a1e44-3b52-4b1e-9a51-2d7c1d1e0b6f"

func dirs(t *testing.T) (string, string) {
	t.Helper()
	root := t.TempDir()
	ws := filepath.Join(root, "workspace")
	if err := os.MkdirAll(ws, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "report.txt"), []byte("quarterly numbers\n"), 0600); err != nil {
		t.Fatal(err)
	}
	ws, _ = filepath.EvalSymlinks(ws)
	return ws, filepath.Join(root, "state", "System")
}

func lines(v ...any) *bytes.Buffer {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	for _, x := range v {
		enc.Encode(x)
	}
	return &b
}

func events(t *testing.T, out *bytes.Buffer) []map[string]any {
	t.Helper()
	var all []map[string]any
	dec := json.NewDecoder(out)
	for dec.More() {
		var e map[string]any
		if err := dec.Decode(&e); err != nil {
			t.Fatal(err)
		}
		all = append(all, e)
	}
	return all
}

func kinds(es []map[string]any) string {
	var k []string
	for _, e := range es {
		k = append(k, e["kind"].(string))
	}
	return strings.Join(k, ",")
}

func thinkLine(ws, op, text string) map[string]any {
	return map[string]any{"protocol": protocol.Version, "op": op, "session": session, "mode": "think", "text": text,
		"human": []string{"cat", "ls", "write"}, "node": map[string]any{"directory": ws, "goal": text, "executables": []string{"cat", "ls"}}}
}

func TestThinkReadsWorkspaceAndResumes(t *testing.T) {
	ws, base := dirs(t)
	m := &model{replies: []string{
		`{"program":"r = tools.cat(3, held(2))"}`,
		`{"message":"The report says quarterly numbers."}`,
		`{"message":"Nothing else."}`,
	}}
	b := Bridge{Base: base, Provider: m}
	var out bytes.Buffer
	in := lines(thinkLine(ws, "open", "report.txt"), map[string]any{"protocol": protocol.Version, "op": "turn", "text": "Anything else?"})
	if err := b.Serve(context.Background(), in, &out); err == nil || !strings.Contains(err.Error(), "EOF") {
		t.Fatal(err)
	}
	es := events(t, &out)
	if kinds(es) != "reply,reply" || es[0]["text"] != "The report says quarterly numbers." {
		t.Fatal(es)
	}
	// The program read the file through fd 3, so the model saw its content.
	if m.calls != 3 {
		t.Fatal(m.calls)
	}
	var header struct {
		Node  Node
		Human []string
	}
	data, err := os.ReadFile(filepath.Join(base, session, "history.json"))
	if err == nil {
		err = json.Unmarshal(data, &header)
	}
	if err != nil || !strings.Contains(string(data), `"Node":{"directory":`) || header.Node.Directory != ws || header.Node.Goal != "report.txt" || len(header.Human) != 3 {
		t.Fatal(header, err)
	}

	// Reopening replays committed history without calling the model.
	open := thinkLine(ws, "open", "")
	open["resume"] = true
	b = Bridge{Base: base, Provider: m}
	out.Reset()
	if err := b.Serve(context.Background(), lines(open), &out); err == nil || !strings.Contains(err.Error(), "EOF") {
		t.Fatal(err)
	}
	es = events(t, &out)
	if kinds(es) != "user,reply,user,reply,ready" || es[2]["text"] != "Anything else?" || m.calls != 3 {
		t.Fatal(kinds(es), m.calls)
	}

	// Changing Think's grants needs a new conversation. Narrowing the Human
	// column without changing what Think holds leaves the approval intact.
	open["node"].(map[string]any)["executables"] = []string{"ls"}
	b = Bridge{Base: base, Provider: m}
	if err := b.Serve(context.Background(), lines(open), &out); err == nil || !strings.Contains(err.Error(), "grants changed") {
		t.Fatal(err)
	}
}

func TestThinkCannotBindWrites(t *testing.T) {
	ws, base := dirs(t)
	open := thinkLine(ws, "open", "hi")
	open["node"].(map[string]any)["executables"] = []string{"cat", "write"}
	b := Bridge{Base: base, Provider: &model{}}
	if err := b.Serve(context.Background(), lines(open), &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "Think cannot bind workspace writes") {
		t.Fatal(err)
	}
}

func TestThinkWritesAreDenied(t *testing.T) {
	ws, base := dirs(t)
	m := &model{replies: []string{
		`{"program":"tools.write(3, held(2), held(2))"}`,
		`{"message":"Could not write."}`,
	}}
	b := Bridge{Base: base, Provider: m}
	var out bytes.Buffer
	b.Serve(context.Background(), lines(thinkLine(ws, "open", "copy.txt")), &out)
	if es := events(t, &out); kinds(es) != "reply" {
		t.Fatal(es)
	}
	if _, err := os.Stat(filepath.Join(ws, "copy.txt")); !os.IsNotExist(err) {
		t.Fatal("Think wrote to the workspace")
	}
}

func editor(ws, mode, program string, grants ...string) map[string]any {
	return map[string]any{"mode": mode, "text": program, "human": grants,
		"node": map[string]any{"directory": ws, "goal": "edit", "executables": grants}}
}

func TestActEditorRunsOnce(t *testing.T) {
	ws, base := dirs(t)
	b := Bridge{Base: base}
	var out bytes.Buffer
	program := "for name in tools.ls(3).stdout.lines():\n    done(tools.cat(3, name).stdout)\n"
	if err := b.Serve(context.Background(), lines(editor(ws, "act", program, "ls", "cat")), &out); err != nil {
		t.Fatal(err)
	}
	es := events(t, &out)
	if kinds(es) != "end" || !strings.Contains(es[0]["output"].(string), "quarterly numbers") {
		t.Fatal(es)
	}
	// A clean read-only editor leaves no host state behind.
	if entries, _ := os.ReadDir(filepath.Join(filepath.Dir(base), "Editors")); len(entries) != 0 {
		t.Fatal(entries)
	}
}

func TestHumanEditorKeepsVariables(t *testing.T) {
	ws, base := dirs(t)
	b := Bridge{Base: base}
	var out bytes.Buffer
	in := lines(editor(ws, "human", "r = tools.cat(3, \"report.txt\")", "cat", "write"), map[string]any{"text": "tools.write(3, \"copy.txt\", r.stdout)"})
	if err := b.Serve(context.Background(), in, &out); err == nil || !strings.Contains(err.Error(), "EOF") {
		t.Fatal(err)
	}
	if es := events(t, &out); kinds(es) != "end,end" {
		t.Fatal(es)
	}
	data, err := os.ReadFile(filepath.Join(ws, "copy.txt"))
	if err != nil || string(data) != "quarterly numbers\n" {
		t.Fatal(string(data), err)
	}
}

// hang blocks the first model request until the worker is stopped.
type hang struct {
	model
	started chan struct{}
	once    sync.Once
}

func (h *hang) Exec(ctx context.Context, x run.Execute) (run.Observation, error) {
	first := false
	h.once.Do(func() { first = true })
	if first {
		close(h.started)
		<-ctx.Done()
		return run.Observation{}, ctx.Err()
	}
	return h.model.Exec(ctx, x)
}

func TestInterruptedTurnRepeatsOnRecover(t *testing.T) {
	ws, base := dirs(t)
	h := &hang{model: model{replies: []string{`{"message":"Recovered."}`}}, started: make(chan struct{})}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error)
	go func() {
		b := Bridge{Base: base, Provider: h}
		done <- b.Serve(ctx, lines(thinkLine(ws, "open", "hello")), &bytes.Buffer{})
	}()
	<-h.started
	cancel()
	<-done

	open := thinkLine(ws, "open", "")
	open["resume"] = true
	var out bytes.Buffer
	b := Bridge{Base: base, Provider: h}
	if err := b.Serve(context.Background(), lines(open), &out); err == nil || !strings.Contains(err.Error(), "reconciliation") {
		t.Fatal("resume without recover must not render an unfinished turn:", err)
	}
	open["recover"] = true
	out.Reset()
	b = Bridge{Base: base, Provider: h}
	if err := b.Serve(context.Background(), lines(open), &out); err == nil || !strings.Contains(err.Error(), "EOF") {
		t.Fatal(err)
	}
	es := events(t, &out)
	if kinds(es) != "notice,user,reply,ready" || es[2]["text"] != "Recovered." {
		t.Fatal(es)
	}
}
