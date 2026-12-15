package capabilities

import (
	"errors"
	"fmt"
	"io/fs"
	"skyra/system/kernel/node"
	"slices"
	"strings"
)

// Approval is supplied by a trusted host, never read from project.json.
type Approval struct {
	Program, Workspace, EntryInput string
	Grants                         []string
}
type Authority struct {
	Human     Approval
	Workspace string
	Allowed   []string
}

func Within(dir, name string) bool {
	return fs.ValidPath(dir) && fs.ValidPath(name) && (dir == "." || dir == name || strings.HasPrefix(name, dir+"/"))
}

func Check(p node.Program, a Authority, input string) error {
	h := a.Human
	if p.Revision == "" || a.Workspace == "" || a.Workspace != h.Workspace || h.Program != node.Digest(p) || h.EntryInput != input {
		return errors.New("approval mismatch")
	}
	l := p.Limits
	if l.Frames <= 0 || l.Processes <= 0 || l.Messages <= 0 || l.Steps <= 0 || l.Bytes <= 0 {
		return errors.New("missing run limits")
	}
	if p.Entry == "" || p.Root == "" || p.Nodes[p.Root].Parent != "" {
		return errors.New("invalid program root")
	}
	for id := range p.Nodes {
		if id == "" {
			return errors.New("empty node id")
		}
		for n, i := id, 0; ; i++ {
			v, ok := p.Nodes[n]
			if !ok || i >= len(p.Nodes) {
				return errors.New("invalid program tree")
			}
			if n == p.Root {
				break
			}
			n = v.Parent
		}
	}
	return nil
}

func Enter(p node.Program, a Authority, id string) (node.Node, error) {
	n, ok := p.Nodes[id]
	im, exists := p.Images[n.Image]
	if !ok || n.Revision == "" || n.Image == "" || !exists || im != node.Pin(im.Source) || !fs.ValidPath(n.Directory) {
		return n, fmt.Errorf("invalid node or image %q", id)
	}
	if _, ok := p.Intents[n.Intent]; n.Intent != "" && !ok {
		return n, errors.New("missing intent")
	}
	for _, op := range n.Capabilities {
		if !slices.Contains(a.Human.Grants, op) || !slices.Contains(a.Allowed, op) {
			return n, fmt.Errorf("unapproved capability %q", op)
		}
	}
	for _, b := range n.Bindings {
		if !Within(n.Directory, b.Path) {
			return n, errors.New("descriptor outside node directory")
		}
		for _, op := range b.Rights {
			if !slices.Contains(n.Capabilities, op) {
				return n, errors.New("undeclared descriptor right")
			}
		}
	}
	return n, nil
}

func Route(p node.Program, from, to, input string, spawn bool) (node.Invocation, error) {
	for _, r := range p.Routes {
		if r.From == from && r.To == to && r.Spawn == spawn && (r.AnyInput || r.Input == input) {
			return r, nil
		}
	}
	return node.Invocation{}, errors.New("invocation denied")
}
