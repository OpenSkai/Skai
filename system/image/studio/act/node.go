package act

import (
	"errors"
	"fmt"
	"slices"

	"skyra/system/runtime/executables/studio/manual"
	"skyra/system/runtime/executables/studio/spec"
)

// Entry is what a Studio frame receives from its host or plan: a goal, an
// optional image, a working directory and the commands it may name. Answers
// from completed children are frame inputs, passed to NewFrame, not fields
// of the entry.
type Entry struct {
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

// NewFrame binds an entry and its children's results to a frame.
func NewFrame(n Entry, results []string) *Frame {
	received := map[string]any{"goal": n.Goal, "directory": n.Directory, "executables": stringsToValues(n.Executables)}
	if n.Image != "" {
		received["image"] = n.Image
	}
	if len(results) > 0 {
		received["results"] = stringsToValues(results)
	}
	tools := make(map[string]string)
	flags := make(map[string]map[string]string)
	for i, name := range n.Executables {
		if cmd, ok := spec.Lookup(name); ok {
			flags[name] = cmd.Flags
		}
		tools[name] = fmt.Sprintf("$1.executables[%d]", i+1)
	}
	return &Frame{Flags: flags, Kind: "act", WorkingDirectory: n.Directory, Held: map[int]any{1: received}, Next: 2, Tools: tools}
}

// Evaluate advances only the supplied frame. The driver answers each Exec.
func Evaluate(frame *Frame, program string, observe func(Exec) Observation) *End {
	return RunSilent(frame, program, caller{frame, observe})
}

type caller struct {
	frame   *Frame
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

// Required by Caller. Studio frames never bind delegate.
func (caller) Delegate(string) (map[string]any, error) {
	return nil, errors.New("an act frame cannot delegate")
}

func EvaluateSession(session *Session, frame *Frame, program string, observe func(Exec) Observation, turn *Notifications) *End {
	return session.Run(frame, program, caller{frame, observe}, turn)
}

// Received is the JSON a Studio image sees as received_json: the entry and
// this frame's results, in the field order the prototype's node used.
func Received(n Entry, results []string) any {
	return struct {
		Results     []string `json:"results,omitempty"`
		Goal        string   `json:"goal"`
		Image       string   `json:"image,omitempty"`
		Directory   string   `json:"directory"`
		Executables []string `json:"executables"`
	}{slices.Clone(results), n.Goal, n.Image, n.Directory, slices.Clone(n.Executables)}
}
