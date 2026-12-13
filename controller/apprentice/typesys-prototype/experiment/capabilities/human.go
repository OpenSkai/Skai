// Package capabilities describes the human's executable grants independently
// of the smaller set bound to a conversation's interpreter.
package capabilities

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	writes "skyra/typesys-prototype/experiment/85-first-writes"
	"skyra/typesys-prototype/experiment/manual"
	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly/spec"
)

const Command = "capabilities"

// Human owns a snapshot of the current grants. Its zero value grants nothing.
type Human struct{ names []string }

func New(names []string) (Human, error) {
	h := Human{names: []string{}}
	for _, name := range names {
		if _, ok := spec.Lookup(name); !ok && !writes.IsWrite(name) {
			return Human{}, fmt.Errorf("unknown human executable %q", name)
		}
		if !slices.Contains(h.names, name) {
			h.names = append(h.names, name)
		}
	}
	slices.Sort(h.names)
	return h, nil
}

func All() Human {
	return defaults(append(spec.Names(), writes.Names()...))
}
func Readers() Human { return defaults(spec.Names()) }
func defaults(names []string) Human {
	h, err := New(names)
	if err != nil {
		panic(err)
	}
	return h
}
func (h Human) Names() []string { return slices.Clone(h.names) }

func (h Human) Check(requested []string) error {
	for _, name := range requested {
		if !slices.Contains(h.names, name) {
			return fmt.Errorf("executable %q is outside the human's grants", name)
		}
	}
	return nil
}

// ParseAllow is shared by both shell commands. Explicitly empty means none.
func ParseAllow(arg string) (Human, error) {
	names, ok := strings.CutPrefix(arg, "--allow=")
	if !ok {
		return Human{}, fmt.Errorf("expected --allow=ls,cat,...")
	}
	if names == "" {
		return New(nil)
	}
	return New(strings.Split(names, ","))
}

type Entry struct {
	Description string            `json:"description,omitempty"`
	Scope       string            `json:"scope,omitempty"`
	Mutates     bool              `json:"mutates,omitempty"`
	Name        string            `json:"name"`
	Flags       map[string]string `json:"flags,omitempty"`
}

func (h Human) List() string {
	entries := make([]Entry, 0, len(h.names))
	for _, name := range h.names {
		cmd, _ := spec.Lookup(name)
		doc, _ := manual.Lookup(name)
		entries = append(entries, Entry{Name: name, Description: doc.Description, Flags: cmd.Flags, Mutates: writes.IsWrite(name)})
	}
	data, _ := json.MarshalIndent(entries, "", "  ")
	return string(data) + "\n"
}

// Exec exposes metadata only. It never dispatches a listed command.
func (h Human) Exec(e node.Exec) node.Observation {
	if len(e.Argv) != 1 || e.Argv[0] != Command || e.FlagCount != 0 {
		return node.Observation{Exit: 1, Stderr: "capabilities takes no arguments"}
	}
	return node.Observation{Stdout: h.List()}
}
