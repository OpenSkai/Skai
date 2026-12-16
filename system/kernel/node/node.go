// Package node describes the resolved, immutable input to a run.
package node

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"skyra/system/kernel/catalog"
	"skyra/system/kernel/handles"
)

// Interface 2 changed the model delta: each held value names its source and
// state appears only when it changes. Runs pinned to 1 need their original runtime.
const Interface = 2

func Digest(v any) string {
	if p, ok := v.(Program); ok {
		v = struct {
			Program Program
			Catalog string
		}{p, catalog.Digest}
	}
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(b))
}

type Image struct {
	Source, Digest string
	Interface      int
}

func Hash(source string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(source))) }
func Pin(source string) Image {
	return Image{source, Hash(source), Interface}
}

type Node struct {
	Parent, Name, Revision, Directory, Intent, Implementation, Image string
	Capabilities                                                     []string
	Bindings                                                         []handles.Binding
}
type Invocation struct {
	From, To string
	Spawn    bool
	Mode     string `json:",omitempty"` // sync, async or both
	// By default only the exact input is allowed.
	Input    string
	AnyInput bool
}
type Endpoint struct {
	Senders, Receivers []string
	Host               bool
}
type Limits struct{ Processes, Frames, Messages, Steps, Bytes int }
type Caps struct{ Model, Exec int }

func (c Caps) Effective(host Caps) Caps {
	limit := func(n, h int) int {
		if n == 0 {
			n = 5
		}
		if h > 0 && h < n {
			return h
		}
		return n
	}
	return Caps{limit(c.Model, host.Model), limit(c.Exec, host.Exec)}
}

type Program struct {
	Caps                  *Caps `json:",omitempty"`
	Revision, Root, Entry string
	Nodes                 map[string]Node
	Images                map[string]Image
	Intents               map[string]string
	Routes                []Invocation
	Endpoints             map[string]Endpoint
	Limits                Limits
}
