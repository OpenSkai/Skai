// Package project models the project independent of the executable plan.
package project

import (
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
)

type Project struct {
	Commits         map[string]Commit         `json:"commits,omitempty"`
	Revision        string                    `json:"revision,omitempty"`
	Version         int                       `json:"version"`
	ID              string                    `json:"id"`
	Root            string                    `json:"root"`
	Nodes           map[string]Node           `json:"nodes"`
	Intents         map[string]string         `json:"intents"`
	Implementations map[string]Implementation `json:"implementations"`
}

type Node struct {
	Revision     string `json:"revision,omitempty"`
	Kind         string `json:"kind,omitempty"`
	Signature    string `json:"signature,omitempty"`
	IntentSource string `json:"intentSource,omitempty"`
	// Imported records the original declaration even after a human rebinds the slot.
	Imported       string `json:"imported,omitempty"`
	Absent         bool   `json:"absent,omitempty"`
	Name           string `json:"name"`
	Parent         string `json:"parent,omitempty"`
	Directory      string `json:"directory,omitempty"`
	Intent         string `json:"intent,omitempty"`
	Implementation string `json:"implementation,omitempty"`
}

type Implementation struct {
	Path    string `json:"path"`
	Symbol  string `json:"symbol,omitempty"`
	Digest  string `json:"digest"`
	Missing bool   `json:"missing,omitempty"`
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func New(name string) Project {
	root := rand.Text()
	return Project{Version: 1, ID: rand.Text(), Root: root, Nodes: map[string]Node{root: {Name: name, Directory: "."}}, Intents: map[string]string{}, Implementations: map[string]Implementation{}}
}

func (p Project) Add(parent, name string) string {
	id := rand.Text()
	p.Nodes[id] = Node{Name: name, Parent: parent}
	return id
}

// Changing the reference leaves prior definitions available to other slots.
func (p Project) SetIntent(id, goal string) error {
	n, ok := p.Nodes[id]
	if !ok {
		return fmt.Errorf("unknown node")
	}
	n.IntentSource = "human"
	n.Intent = ""
	if strings.TrimSpace(goal) != "" {
		n.Intent = digest([]byte(goal))
		p.Intents[n.Intent] = goal
	}
	p.Nodes[id] = n
	return nil
}

func local(path string) bool {
	return filepath.IsLocal(path) && filepath.Clean(path) == path && !excluded(path)
}
func (p Project) Validate() error {
	if p.Version != 1 || p.ID == "" || p.Root == "" || p.Nodes[p.Root].Directory != "." || p.Nodes[p.Root].Parent != "" || p.Intents == nil || p.Implementations == nil {
		return fmt.Errorf("invalid project header or root")
	}
	for id, goal := range p.Intents {
		if strings.TrimSpace(goal) == "" || id != digest([]byte(goal)) {
			return fmt.Errorf("invalid intent %s", id)
		}
	}
	for id, i := range p.Implementations {
		if id == "" || !local(i.Path) || i.Path == "." || len(i.Digest) != 64 {
			return fmt.Errorf("invalid implementation %s", id)
		}
	}
	dirs := map[string]bool{}
	for id, n := range p.Nodes {
		if id == "" || strings.TrimSpace(n.Name) == "" {
			return fmt.Errorf("empty node identity or name")
		}
		if n.Intent != "" && p.Intents[n.Intent] == "" {
			return fmt.Errorf("missing intent on %s", id)
		}
		if n.Implementation != "" && p.Implementations[n.Implementation].Path == "" {
			return fmt.Errorf("unknown implementation on %s", id)
		}
		if d := n.Directory; d != "" {
			if !local(d) || dirs[d] {
				return fmt.Errorf("invalid directory %q", d)
			}
			dirs[d] = true
		}
		seen := map[string]bool{}
		for k := id; k != p.Root; k = p.Nodes[k].Parent {
			if k == "" || seen[k] {
				return fmt.Errorf("orphan or cycle at %s", id)
			}
			seen[k] = true
		}
	}
	return nil
}
