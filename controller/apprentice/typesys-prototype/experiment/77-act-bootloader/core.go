// Package boot runs a single act node. Its only effect is an Exec request.
package boot

import (
	"encoding/json"
	"slices"

	"skyra/typesys-prototype/act"
	"skyra/typesys-prototype/experiment/node"
)

type Node = node.Node
type Exec = node.Exec
type Observation = node.Observation

type Core struct{ node Node }

func Boot(n Node) Core {
	n.Executables = slices.Clone(n.Executables)
	return Core{node: n}
}

// Prompt describes the same bindings that Run installs.
func (c Core) Prompt() string {
	raw, _ := json.Marshal(c.node)
	return "Write one Starlark program.\nreceived = " + string(raw) + "\n" + act.Doc(node.Frame(c.node))
}

// Result retains the frame so the handles in End.Final can be resolved.
type Result struct {
	Frame *act.Frame
	End   *act.End
}

// Run evaluates the supplied program. Each call suspends the interpreter
// on the Go call stack until the surrounding driver supplies an observation.
// The core owns all frame mutation and never starts a process.
func (c Core) Run(program string, observe func(Exec) Observation) Result {
	return c.RunWithStatus(program, observe, &act.Notifications{Turn: 1})
}

// RunWithStatus owns fresh globals and a fresh budget for this one program.
func (c Core) RunWithStatus(program string, observe func(Exec) Observation, notices *act.Notifications) Result {
	frame := node.Frame(c.node)
	*notices = act.Notifications{Turn: 1, Emit: notices.Emit}
	end := node.EvaluateSession(&act.Session{}, frame, program, observe, notices)
	return Result{frame, end}
}
