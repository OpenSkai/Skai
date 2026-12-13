package references

import (
	"encoding/json"
	"fmt"
	"strconv"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
)

type Value struct {
	Name   string `json:"name,omitempty"`
	Ref    string `json:"ref,omitempty"`
	Kind   string `json:"kind"`
	Text   string `json:"text"`
	Source string `json:"source,omitempty"`
}
type Context struct {
	Focus     string  `json:"focus,omitempty"`
	Ref       string  `json:"ref"`
	Held      []Value `json:"held,omitempty"`
	Variables []Value `json:"variables,omitempty"`
	Directory string  `json:"directory"`
	Next      int     `json:"next"`
}

func describe(v any) Value {
	switch x := v.(type) {
	case nil:
		return Value{Kind: "unbound"}
	case string:
		return Value{Kind: "text", Text: x}
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	kind := "value"
	switch x := v.(type) {
	case map[string]any:
		kind = "dictionary"
		if x["argv"] != nil && x["exit"] != nil {
			kind = "result"
			if x["type"] == "reconstruction" && x["candidate"] != nil {
				kind = "reconstruction"
			}
		}
	case []any:
		kind = "list"
	}
	return Value{Kind: kind, Text: string(b)}
}

// Capture sends new levels once and snapshots names at the time of the reply.
// It does not allocate a held level or participate in the model prompt.
func Capture(r *images.Runtime, from, turn int) *Context {
	f := r.Snapshot()
	c := &Context{Ref: fmt.Sprintf("$C%d", turn), Directory: f.WorkingDirectory, Next: f.Next}
	if f.Selection != nil {
		c.Focus = f.Selection.Focus
	}
	for n := max(1, from); n < f.Next; n++ {
		raw, ok := f.Held[n]
		if !ok {
			continue
		}
		v := describe(raw)
		v.Ref = fmt.Sprintf("$%d", n)
		v.Source = f.Authored[n]
		if m, ok := raw.(map[string]any); ok && m["type"] == "intent_proposal" && v.Source == "think" {
			v.Kind = "intent_proposal"
		}
		if n == 1 {
			v.Source = "node"
		} else if v.Source == "" {
			if result, ok := raw.(map[string]any); ok && result["verdict"] != nil {
				v.Source = "judge"
			} else if v.Kind == "reconstruction" {
				v.Source = "Act"
			} else if v.Kind == "result" {
				v.Source = "executable"
			} else {
				v.Source = "human"
			}
		}
		c.Held = append(c.Held, v)
	}
	for _, b := range r.Bindings() {
		// The UI resolves whole handles from the held table at this turn.
		if len(b.Ref) > 1 && b.Ref[0] == '$' {
			if _, err := strconv.Atoi(b.Ref[1:]); err == nil {
				c.Variables = append(c.Variables, Value{Name: b.Name, Ref: b.Ref, Kind: "handle"})
				continue
			}
		}
		v := describe(b.Value)
		v.Name = b.Name
		v.Ref = b.Ref
		v.Source = "local"
		if b.Ref != "" {
			v.Source = "derived"
		}
		c.Variables = append(c.Variables, v)
	}
	return c
}
