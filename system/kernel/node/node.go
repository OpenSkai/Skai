// Package node describes the resolved, immutable input to a run.
package node

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"skyra/system/kernel/handles"
)

const Interface = 1

func Digest(v any) string {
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
	From, To    string
	Spawn, Wait bool
	// By default only the exact input is allowed.
	Input    string
	AnyInput bool
}
type Endpoint struct {
	Senders, Receivers []string
	Host               bool
}
type Limits struct{ Processes, Frames, Messages, Steps, Bytes int }
type Program struct {
	Revision, Root, Entry string
	Nodes                 map[string]Node
	Images                map[string]Image
	Intents               map[string]string
	Routes                []Invocation
	Endpoints             map[string]Endpoint
	Limits                Limits
}
