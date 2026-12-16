// Package studio connects the desktop to one kernel run. The desktop's
// toggles become an approval once, and every request after that is an
// ordinary kernel request on a workspace descriptor.
package studio

import (
	_ "embed"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"skyra/system/image/act"
	"skyra/system/image/think"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/node"
)

//go:embed human.star
var humanSource string

// Endpoint carries the person's messages into a conversation or REPL.
const Endpoint = "user"

// Revision names the program shape. A change needs fresh approval.
const Revision = "studio-4"

// The desktop's Human and Think columns toggle commands. Each maps onto one
// descriptor right; the kernel checks rights, never command names.
var commands = map[string]string{
	"ls": capabilities.List, "stat": capabilities.List, "du": capabilities.List,
	"cat": capabilities.Read, "head": capabilities.Read, "tail": capabilities.Read,
	"grep": capabilities.Read, "wc": capabilities.Read, "file": capabilities.Read,
	"pwd":   "",
	"write": capabilities.Write, "edit": capabilities.Edit, "mkdir": capabilities.Mkdir,
}

// Rights maps toggled commands to descriptor rights in vocabulary order.
func Rights(names []string) ([]string, error) {
	var rights []string
	for _, name := range names {
		r, ok := commands[name]
		if !ok {
			return nil, fmt.Errorf("unknown executable %q", name)
		}
		if r != "" && !slices.Contains(rights, r) {
			rights = append(rights, r)
		}
	}
	return slices.DeleteFunc(capabilities.Rights(), func(r string) bool { return !slices.Contains(rights, r) }), nil
}

type Node struct {
	Directory   string   `json:"directory"`
	Goal        string   `json:"goal"`
	Executables []string `json:"executables"`
}

// Definition is what the desktop asks for when it opens a channel.
type Definition struct {
	Mode  string
	Node  Node
	Human []string
}

// program builds the one-node program for a mode. Think runs the kernel's
// conversation image on a read-only workspace. An editor runs the Human's
// Act program once, or a REPL across several.
func (d Definition) program() (node.Program, error) {
	if !filepath.IsAbs(d.Node.Directory) {
		return node.Program{}, errors.New("expected an absolute workspace")
	}
	asked, err := Rights(d.Node.Executables)
	if err != nil {
		return node.Program{}, err
	}
	human, err := Rights(d.Human)
	if err != nil {
		return node.Program{}, err
	}
	for _, r := range asked {
		if !slices.Contains(human, r) {
			return node.Program{}, fmt.Errorf("right %q is outside the Human's grants", r)
		}
	}
	var image node.Image
	caps := []string{"reply", "notify"}
	intent := "Run the Human's program on the workspace descriptor fd 3."
	switch d.Mode {
	case "think":
		if slices.ContainsFunc(asked, capabilities.Mutates) {
			return node.Program{}, errors.New("Think cannot bind workspace writes")
		}
		image = think.Conversation()
		caps = append(caps, "model", "create")
		intent = "Work with the person in Skyra Studio. fd 3 is the workspace root, read-only."
	case "act":
		image = act.Image()
	case "human":
		image = node.Pin(humanSource)
		caps = append(caps, "create")
	default:
		return node.Program{}, errors.New("unknown Studio mode")
	}
	n := node.Node{Name: d.Mode, Revision: "1", Directory: ".", Intent: "entry", Image: d.Mode, Capabilities: append(caps, asked...)}
	if len(asked) > 0 {
		n.Bindings = []handles.Binding{{FD: 3, Path: ".", Rights: asked}}
	}
	return node.Program{
		Revision: Revision, Root: d.Mode, Entry: d.Mode,
		Nodes:     map[string]node.Node{d.Mode: n},
		Images:    map[string]node.Image{d.Mode: image},
		Intents:   map[string]string{"entry": intent},
		Endpoints: map[string]node.Endpoint{Endpoint: {Host: true, Receivers: []string{d.Mode}}},
		Limits:    node.Limits{Frames: 4096, Processes: 1, Messages: 1, Steps: 100000, Bytes: 64 << 20},
	}, nil
}

// approve grants exactly the program's capabilities, all of which came from
// the Human's toggles or the mode. The approval is never replaced.
func approve(p node.Program, workspace, input string) capabilities.Authority {
	grants := slices.Clone(p.Nodes[p.Entry].Capabilities)
	slices.Sort(grants)
	return capabilities.Authority{Workspace: workspace, Allowed: grants, Human: capabilities.Approval{Workspace: workspace, Program: node.Digest(p), EntryInput: input, Grants: grants}}
}

func mutates(names []string) bool {
	rights, _ := Rights(names)
	return slices.ContainsFunc(rights, capabilities.Mutates)
}

func trimmed(s string) bool { return strings.TrimSpace(s) != "" }
