package provider

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTranscriptRebuildsLastRequest(t *testing.T) {
	base := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", base)
	const id = "114cc32a-efa9-4896-8a5f-cc71c822a27b"
	dir := filepath.Join(base, "projects", "-provider")
	os.MkdirAll(dir, 0700)
	reminder := json.RawMessage(`[{"type":"text","text":"<system-reminder>added & kept</system-reminder>"}]`)
	first := json.RawMessage(`[{"type":"text","text":"hi"}]`)
	reply := json.RawMessage(`[{"type":"text","text":"ok"}]`)
	var lines []string
	add := func(v any) { b, _ := json.Marshal(v); lines = append(lines, string(b)) }
	add(map[string]any{"type": "api-request-shape", "shapeHash": "s", "shape": map[string]any{"system": []any{map[string]string{"text": "CLI prefix"}, map[string]string{"text": "Think"}}}})
	add(map[string]any{"type": "api-request-blob", "hash": "b1", "message": map[string]any{"role": "user", "content": reminder}})
	add(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": "next\n"}})
	add(map[string]any{"type": "assistant", "message": map[string]any{"role": "assistant", "id": "m", "content": reply}})
	add(map[string]any{"type": "api-request", "shapeHash": "s", "keep": 0, "tail": []string{"b1", hash("user", first)}})
	add(map[string]any{"type": "api-request", "shapeHash": "s", "keep": 2, "tail": []string{hash("assistant", reply), hash("user", json.RawMessage(`[{"type":"text","text":"next\n"}]`)), "gone"}})
	os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(strings.Join(lines, "\n")+"\n"), 0600)

	w, err := Transcript(id)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, m := range w.Messages {
		got = append(got, m.Role+":"+strings.Join(m.Text, "|"))
	}
	want := "user:<system-reminder>added & kept</system-reminder>,unknown:[message " + hash("user", first)[:12] + " is not in the transcript],assistant:ok,user:next\n,unknown:[message gone is not in the transcript]"
	if strings.Join(w.System, "|") != "CLI prefix|Think" || strings.Join(got, ",") != want {
		t.Fatalf("%q\n%q", w.System, strings.Join(got, ","))
	}
	if _, err := Transcript("../x"); err == nil {
		t.Fatal("accepted a path as a session id")
	}
}
