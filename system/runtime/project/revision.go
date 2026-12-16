package project

import (
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
)

// All inputs here are JSON data with string keys. encoding/json sorts the keys.
func contentID(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return digest(b)
}

func nodeRevision(id string, n Node, children []string, code Implementation) string {
	n.Revision = ""
	return contentID(struct {
		ID       string
		Slot     Node
		Children []string
		Code     Implementation
	}{id, n, children, code})
}

// Recompute derived revisions at every snapshot boundary. Direct edges belong
// to the slot. Descendant contents belong to the tree, not to every ancestor.
func (p *Project) revise() {
	children := map[string][]string{}
	for id, n := range p.Nodes {
		children[n.Parent] = append(children[n.Parent], id)
	}
	versions := make(map[string]string, len(p.Nodes))
	for id, n := range p.Nodes {
		slices.Sort(children[id])
		n.Revision = nodeRevision(id, n, children[id], p.Implementations[n.Implementation])
		versions[id] = n.Revision
		p.Nodes[id] = n
	}
	p.Revision = contentID(struct {
		ID, Root string
		Nodes    map[string]string
	}{p.ID, p.Root, versions})
}

// Independent scans of new declarations should agree before the next save.
// Never reuse a previous slot after its owner moved to another path.
func (p Project) discoveredID(kind string, keys ...string) string {
	for i := 0; ; i++ {
		id := contentID([]any{p.ID, kind, keys, i})[:32]
		_, node := p.Nodes[id]
		_, code := p.Implementations[id]
		if !node && !code {
			return id
		}
	}
}
func (p Project) discoveredSlot(parent, name, kind string, keys ...string) string {
	id := p.discoveredID(kind, keys...)
	p.Nodes[id] = Node{Name: name, Parent: parent}
	return id
}

// IntentEdit is a conditional edit to one imported slot. Other slots may
// have changed since the author inspected the project.
type IntentEdit struct {
	TreeID   string `json:"treeID"`
	Branch   string `json:"branch"`
	Head     string `json:"head"`
	Node     string `json:"node"`
	Revision string `json:"revision"`
	Goal     string `json:"goal"`
	Proposed bool   `json:"proposed"`
}

func ApplyIntent(root *os.Root, edit IntentEdit) (Snapshot, error) {
	s, err := Scan(root)
	if err != nil {
		return s, err
	}
	if s.Base == "" || s.Project.ID != edit.TreeID || s.Branch != edit.Branch || (s.Branch == "" && s.Head != edit.Head) {
		return s, errors.New("project or branch changed, review the working tree again")
	}
	n, ok := s.Project.Nodes[edit.Node]
	if !ok || edit.Revision == "" || n.Revision != edit.Revision {
		return s, errors.New("node changed since review, reload the working tree before editing its intent")
	}
	if edit.Proposed && strings.TrimSpace(edit.Goal) == "" {
		return s, errors.New("empty proposed intent")
	}
	if err = s.Project.SetIntent(edit.Node, edit.Goal); err != nil {
		return s, err
	}
	if edit.Proposed {
		n = s.Project.Nodes[edit.Node]
		n.IntentSource = "think"
		s.Project.Nodes[edit.Node] = n
	}
	return Save(root, s)
}
