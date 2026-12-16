package capabilities

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"skyra/system/kernel/node"
	"slices"
	"strings"
)

// Descriptor rights are a closed vocabulary. A binding or an open may carry
// only these. Every file operation requires one or more of them on the
// descriptor it names.
const (
	Read  = "read"
	List  = "list"
	Write = "write"
	Edit  = "edit"
	Mkdir = "mkdir"
)

var rights = []string{Read, List, Write, Edit, Mkdir}

func Rights() []string { return slices.Clone(rights) }

// IsRight reports whether name is a descriptor right.
func IsRight(name string) bool { return slices.Contains(rights, name) }

// Mutates reports whether a right lets an operation change the workspace.
func Mutates(right string) bool { return right == Write || right == Edit || right == Mkdir }

// Operation declares what a request needs. Rights are checked on the named
// descriptor. Capabilities are non-file grants the frame must hold, such as
// native_go for composite tools that compile and run code.
type Operation struct {
	Rights       []string
	Capabilities []string
}

// NativeGo authorizes compilation and test execution in a private copy.
const NativeGo = "native_go"

// Only a built-in can turn a publication grant into an exact output fd.
// These grants never confer a general workspace write right.
const (
	PublishEvidence  = "publish_evidence"
	PublishChallenge = "publish_challenge"
	PublishRuntime   = "publish_runtime"
)

var operations = map[string]Operation{
	// Text and metadata operations on a bounded snapshot.
	"read": {Rights: []string{Read}}, "cat": {Rights: []string{Read}},
	"head": {Rights: []string{Read}}, "tail": {Rights: []string{Read}},
	"grep": {Rights: []string{Read}}, "wc": {Rights: []string{Read}},
	"file": {Rights: []string{Read}}, "tree": {Rights: []string{Read}},
	"ls": {Rights: []string{List}}, "stat": {Rights: []string{List}},
	"du": {Rights: []string{List}},
	// Mutations.
	"write": {Rights: []string{Write}}, "edit": {Rights: []string{Edit}},
	"mkdir": {Rights: []string{Mkdir}}, "apply": {Rights: []string{Edit}},

	// Studio's composite Think tools. Each names the workspace descriptor.
	// Evidence they record under .skyra and build/runtimes is the tool's
	// own output, not a workspace write the frame can direct.
	"project.tree":                 scan,
	"conversion.status":            scan,
	"conversion.inspect":           scan,
	"conversion.missing_intents":   scan,
	"conversion.candidates":        scan,
	"conversion.verifications":     scan,
	"conversion.blocked":           scan,
	"conversion.pending":           scan,
	"conversion.samples":           scan,
	"conversion.propose":           scan,
	"conversion.callers":           scan,
	"conversion.dependencies":      scan,
	"conversion.tests":             scan,
	"conversion.history":           scan,
	"conversion.reconstruct":       recordCandidate,
	"conversion.challenge":         challenge,
	"conversion.draft_reconstruct": generate,
	"conversion.draft_challenge":   challenge,
	"conversion.verify":            verify,
	"conversion.build":             build,
	"conversion.draft_verify":      native,
	"judge":                        {Capabilities: []string{"model"}},
	// Plan writes a proposed tree as a new file in the workspace root.
	"planner.save": {Rights: []string{Write}},

	// Plan actions a Human button authorizes, one per run.
	"plan.scan": scan, "plan.show": scan, "plan.source": scan, "plan.candidates": scan,
	"plan.import":      manifest,
	"plan.save":        manifest,
	"plan.intent":      manifest,
	"plan.decide":      {Rights: []string{Read, List, Write, Edit, Mkdir}, Capabilities: []string{NativeGo}},
	"plan.reverify":    native,
	"plan.reconstruct": recordCandidate,
	"plan.verify":      verify,
	"plan.build":       build,
	"plan.apply":       {Rights: []string{Read, List, Edit}, Capabilities: []string{NativeGo, PublishEvidence}},
}

var (
	recordCandidate = Operation{Rights: []string{Read, List}, Capabilities: []string{"model", PublishEvidence}}
	challenge       = Operation{Rights: []string{Read, List}, Capabilities: []string{"model", PublishChallenge}}
	verify          = Operation{Rights: []string{Read, List}, Capabilities: []string{NativeGo, PublishEvidence}}
	build           = Operation{Rights: []string{Read, List}, Capabilities: []string{NativeGo, PublishEvidence, PublishRuntime}}
	scan            = Operation{Rights: []string{Read, List}}
	generate        = Operation{Rights: []string{Read, List}, Capabilities: []string{"model"}}
	native          = Operation{Rights: []string{Read, List}, Capabilities: []string{NativeGo}}
	manifest        = Operation{Rights: []string{Read, List, Write, Edit, Mkdir}}
)

// Primitives are granted by name and touch no descriptor. capabilities
// lists the approval's grants as metadata and dispatches nothing.
var Primitives = []string{"notify", "reply", "help", "model", "capabilities"}

func Lookup(name string) (Operation, bool) {
	op, ok := operations[name]
	return Operation{slices.Clone(op.Rights), slices.Clone(op.Capabilities)}, ok
}

// Operations lists every descriptor operation whose requirements are met by
// grants, in name order. Composite tools, whose names are namespaced or
// which name no descriptor, are dispatched by their host and not listed.
func Operations(grants []string) []string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(operations)) {
		op := operations[name]
		if len(op.Rights) > 0 && !strings.Contains(name, ".") && !slices.ContainsFunc(op.Rights, func(r string) bool { return !slices.Contains(grants, r) }) &&
			!slices.ContainsFunc(op.Capabilities, func(c string) bool { return !slices.Contains(grants, c) }) {
			names = append(names, name)
		}
	}
	return names
}

// Approval is supplied by a trusted host, never read from project.json.
type Approval struct {
	Program, Workspace, EntryInput string
	Grants                         []string
}
type Authority struct {
	Caps      *node.Caps `json:",omitempty"`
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
	for _, c := range []*node.Caps{a.Caps, p.Caps} {
		if c != nil && (c.Model < 0 || c.Exec < 0) {
			return errors.New("negative cap")
		}
	}
	for _, route := range p.Routes {
		switch route.Mode {
		case "sync", "async", "both":
		default:
			return errors.New("invalid invocation mode")
		}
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
		if len(b.Rights) == 0 {
			return n, errors.New("descriptor without rights")
		}
		for _, op := range b.Rights {
			if !IsRight(op) {
				return n, fmt.Errorf("unknown descriptor right %q", op)
			}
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
