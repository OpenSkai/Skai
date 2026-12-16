package studio

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"

	"skyra/system/host/boot"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/node"
)

// Studio's Human and Think columns toggle commands. The projection maps each
// command onto the kernel's closed rights vocabulary. The kernel checks the
// right on the descriptor each request names; the prototype dialect still
// refuses a command its node was not given, so a toggle can only narrow.
var commands = map[string]string{
	"ls": capabilities.List, "stat": capabilities.List, "du": capabilities.List,
	"cat": capabilities.Read, "head": capabilities.Read, "tail": capabilities.Read,
	"grep": capabilities.Read, "wc": capabilities.Read, "file": capabilities.Read,
	"pwd":   "",
	"write": capabilities.Write, "edit": capabilities.Edit, "mkdir": capabilities.Mkdir,
}

// readers lists the read-only commands in the order the planner prompt names them.
var readers = []string{"ls", "cat", "head", "tail", "grep", "wc", "stat", "file", "du", "pwd"}

// Readers returns the read-only commands.
func Readers() []string { return slices.Clone(readers) }

// Commands validates a toggle list and returns it sorted without repeats.
func Commands(names []string) ([]string, error) {
	out := []string{}
	for _, name := range names {
		if _, ok := commands[name]; !ok {
			return nil, fmt.Errorf("unknown human executable %q", name)
		}
		out = append(out, name)
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// Rights maps commands to descriptor rights, in vocabulary order.
func Rights(names []string) []string {
	var rights []string
	for _, r := range capabilities.Rights() {
		for _, name := range names {
			if commands[name] == r {
				rights = append(rights, r)
				break
			}
		}
	}
	return rights
}

func mutates(names []string) bool {
	return slices.ContainsFunc(Rights(names), capabilities.Mutates)
}

// Studio's frames always use these non-file capabilities. Native Go is
// approved for Think; the per-turn switch can only narrow it.
var studioCapabilities = []string{"reply", "notify", "model", "help", "capabilities", "create", capabilities.NativeGo}

// Think's built-in reviews require both tree readers. Model outputs
// can only be published by the corresponding review program. The Native
// Go switch is also checked at dispatch for runtime builds.
func reviewGrants(commands []string) []string {
	if !slices.Contains(commands, "ls") || !slices.Contains(commands, "cat") {
		return nil
	}
	return []string{capabilities.PublishEvidence, capabilities.PublishChallenge, capabilities.PublishRuntime}
}

// approve turns the Human column into an approval for exactly this program
// and first input. The grants come from the Human's toggles, never from the
// operations the program happens to need, so the kernel's entry check can
// refuse a node that asks for more.
// extra names rights a Human action approves directly, such as the Plan
// button's one new plan file.
func approve(p node.Program, workspace, input string, human []string, extra ...string) (capabilities.Authority, error) {
	names, err := Commands(human)
	if err != nil {
		return capabilities.Authority{}, err
	}
	grants := append(append(Rights(names), studioCapabilities...), extra...)
	if p.Entry == "think" {
		grants = append(grants, reviewGrants(names)...)
	}
	slices.Sort(grants)
	grants = slices.Compact(grants)
	return capabilities.Authority{Workspace: workspace, Allowed: grants, Human: capabilities.Approval{Workspace: workspace, Program: node.Digest(p), EntryInput: input, Grants: grants}}, nil
}

// load writes the program and approval to a private host directory and reads
// them back through the loader the system command uses. An existing approval
// is never replaced, so a changed Human column needs a new run.
func load(dir string, p node.Program, a capabilities.Authority) (node.Program, capabilities.Authority, error) {
	if err := boot.WriteApproved(dir, p, a); err != nil {
		return p, a, err
	}
	return boot.Approved(dir)
}

// reapprove checks a saved approval against the current Human column.
func reapprove(dir string, p node.Program, human []string) (capabilities.Authority, error) {
	saved, a, err := boot.Approved(dir)
	if err != nil {
		return a, err
	}
	fresh, err := approve(p, a.Workspace, a.Human.EntryInput, human)
	if err != nil {
		return a, err
	}
	if node.Digest(saved) != node.Digest(p) || node.Digest(fresh) != node.Digest(a) {
		return a, errors.New("Human grants changed since approval; start a new conversation for fresh approval")
	}
	return a, nil
}

func outside(workspace, dir string) error {
	ws, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return err
	}
	if d, err := filepath.EvalSymlinks(dir); err == nil {
		dir = d
	}
	if !boot.Outside(ws, dir) {
		return errors.New("Studio state must be outside the workspace")
	}
	return nil
}

// within checks that a tree asks only for commands in the Human column.
func within(human, requested []string) error {
	for _, name := range requested {
		if !slices.Contains(human, name) {
			return fmt.Errorf("executable %q is outside the human's grants", name)
		}
	}
	return nil
}
