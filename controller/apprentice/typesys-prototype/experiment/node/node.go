// Package node binds node fields to the Skyra Starlark library.
package node

import (
	"errors"
	"fmt"
	"slices"

	"skyra/typesys-prototype/act"
	"skyra/typesys-prototype/experiment/manual"
	"skyra/typesys-prototype/experiment/readonly/spec"
)

type Node struct {
	// Results are runtime inputs from completed children, never supplied by YAML.
	Results []string `json:"results,omitempty" yaml:"-"`

	Goal        string   `json:"goal" yaml:"goal"`
	Image       string   `json:"image,omitempty" yaml:"image"`
	Directory   string   `json:"directory" yaml:"directory"`
	Executables []string `json:"executables" yaml:"executables,flow"`
}

type Exec struct {
	FlagCount int // number of explicit flag handles immediately after argv[0]
	Directory string
	Argv      []string
	Origins   []string // optional, indexed like Argv. Only path operands use them.
}

type Observation struct {
	Origin         string // override when names are relative to a different directory
	Exit           int
	Stdout, Stderr string
}

func stringsToValues(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

func Frame(n Node) *act.Frame {
	received := map[string]any{"goal": n.Goal, "directory": n.Directory, "executables": stringsToValues(n.Executables)}
	if n.Image != "" {
		received["image"] = n.Image
	}
	if len(n.Results) > 0 {
		received["results"] = stringsToValues(n.Results)
	}
	tools := make(map[string]string)
	flags := make(map[string]map[string]string)
	for i, name := range n.Executables {
		if cmd, ok := spec.Lookup(name); ok {
			flags[name] = cmd.Flags
		}
		tools[name] = fmt.Sprintf("$1.executables[%d]", i+1)
	}
	return &act.Frame{Flags: flags, Kind: "act", WorkingDirectory: n.Directory, Held: map[int]any{1: received}, Next: 2, Tools: tools}
}

// Evaluate advances only the supplied frame. The driver answers each Exec.
func Evaluate(frame *act.Frame, program string, observe func(Exec) Observation) *act.End {
	return act.RunSilent(frame, program, caller{frame, observe})
}

type caller struct {
	frame   *act.Frame
	observe func(Exec) Observation
}

func (c caller) Act(step string, argv []string) (map[string]any, error) {
	return c.ActWithOrigins(step, argv, nil, 0)
}

func (c caller) ActWithOrigins(_ string, argv, origins []string, flagCount int) (map[string]any, error) {
	cwd := c.frame.WorkingDirectory
	var o Observation
	if len(argv) == 2 && argv[0] == "help" && c.frame.Selection == nil {
		if _, ok := c.frame.Tools[argv[1]]; !ok {
			return nil, fmt.Errorf("unbound executable")
		}
		doc, err := manual.Help(argv[1])
		if err != nil {
			return nil, err
		}
		o.Stdout = doc
	} else {
		o = c.observe(Exec{FlagCount: flagCount, Directory: cwd, Argv: slices.Clone(argv), Origins: origins})
	}
	if o.Origin == "" {
		o.Origin = cwd
	}
	if argv[0] == "cd" && o.Exit == 0 {
		c.frame.WorkingDirectory = o.Stdout
	}
	return map[string]any{"cwd": cwd, "origin": o.Origin, "exit": o.Exit, "stdout": o.Stdout, "stderr": o.Stderr, "argv": stringsToValues(argv)}, nil
}

// Required by act.Caller. Act frames never bind delegate.
func (caller) Delegate(string) (map[string]any, error) {
	return nil, errors.New("an act frame cannot delegate")
}

func EvaluateSession(session *act.Session, frame *act.Frame, program string, observe func(Exec) Observation, turn *act.Notifications) *act.End {
	return session.Run(frame, program, caller{frame, observe}, turn)
}
