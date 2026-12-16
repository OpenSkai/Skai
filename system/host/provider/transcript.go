package provider

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
)

// Window is the request the Claude CLI last sent for a session, rebuilt
// from the CLI's own transcript: its system blocks, then every message,
// including the text the CLI adds itself.
type Window struct {
	System   []string  `json:"system"`
	Messages []Message `json:"messages"`
}
type Message struct {
	Role string   `json:"role"`
	Text []string `json:"text"`
}

var sessionID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// Transcript reads the window for session from the CLI's transcript.
func Transcript(session string) (Window, error) {
	var w Window
	if !sessionID.MatchString(session) {
		return w, errors.New("invalid session id")
	}
	base := os.Getenv("CLAUDE_CONFIG_DIR")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return w, err
		}
		base = filepath.Join(home, ".claude")
	}
	files, _ := filepath.Glob(filepath.Join(base, "projects", "*", session+".jsonl"))
	if len(files) != 1 {
		return w, errors.New("no Claude transcript for this session")
	}
	f, err := os.Open(files[0])
	if err != nil {
		return w, err
	}
	defer f.Close()
	// A request names its system blocks by shape and its messages by hash.
	// Messages the transcript already holds as turns have no separate blob.
	type msg struct {
		Role    string          `json:"role"`
		Content json.RawMessage `json:"content"`
	}
	type entry struct {
		Type      string
		Message   msg
		Hash      string
		ShapeHash string
		Shape     struct{ System []struct{ Text string } }
		Keep      int
		Tail      []string
	}
	blobs, shapes := map[string]msg{}, map[string][]string{}
	var order []string
	r := bufio.NewReader(f)
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			var e entry
			if json.Unmarshal(line, &e) != nil {
				continue
			}
			switch e.Type {
			case "api-request-blob":
				blobs[e.Hash] = e.Message
			case "user", "assistant":
				if m, ok := normal(e.Message.Role, e.Message.Content); ok {
					blobs[hash(e.Message.Role, m)] = msg{e.Message.Role, m}
				}
			case "api-request-shape":
				var system []string
				for _, s := range e.Shape.System {
					system = append(system, s.Text)
				}
				shapes[e.ShapeHash] = system
			case "api-request":
				if e.Keep > len(order) {
					return w, errors.New("transcript request keeps more messages than it had")
				}
				order = append(order[:e.Keep:e.Keep], e.Tail...)
				w.System = shapes[e.ShapeHash]
			}
		}
		if err != nil {
			break
		}
	}
	if order == nil {
		return w, errors.New("the transcript has no request yet")
	}
	for _, h := range order {
		m, ok := blobs[h]
		if !ok {
			w.Messages = append(w.Messages, Message{"unknown", []string{"[message " + h[:min(12, len(h))] + " is not in the transcript]"}})
			continue
		}
		w.Messages = append(w.Messages, Message{m.Role, text(m.Content)})
	}
	return w, nil
}

// normal gives content as the list of blocks the CLI hashes.
func normal(role string, content json.RawMessage) (json.RawMessage, bool) {
	if role == "" || len(content) == 0 {
		return nil, false
	}
	var s string
	if json.Unmarshal(content, &s) == nil {
		content, _ = json.Marshal([]map[string]string{{"type": "text", "text": s}})
	}
	return content, true
}

// hash is the CLI's message key: SHA-256 of compact JSON with sorted keys.
func hash(role string, content json.RawMessage) string {
	var blocks any
	json.Unmarshal(content, &blocks)
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.Encode(map[string]any{"content": blocks, "role": role})
	sum := sha256.Sum256(bytes.TrimSuffix(b.Bytes(), []byte("\n")))
	return hex.EncodeToString(sum[:])
}

// text shows each block: its text, or the block itself when it has none.
func text(content json.RawMessage) []string {
	var blocks []map[string]any
	if json.Unmarshal(content, &blocks) != nil {
		var s string
		json.Unmarshal(content, &s)
		return []string{s}
	}
	var out []string
	for _, b := range blocks {
		if t, ok := b["text"].(string); ok {
			out = append(out, t)
			continue
		}
		data, _ := json.Marshal(b)
		out = append(out, string(data))
	}
	return out
}
