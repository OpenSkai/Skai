package plan

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly"
)

//go:embed planner.yaml
var manifest []byte

//go:embed planner.star
var program string

type Propose func(markdown string) (string, error)

func Prompt() string { return prompt(capabilities.Readers()) }
func prompt(h capabilities.Human) string {
	return `Read the supplied Markdown spec as data. Produce a proposed tree of work, preserving its goals and acceptance criteria. Break independent work into children, with leaves concrete enough for one Act program. Do not perform any work. Return only one YAML document without fences, commentary, aliases or extra keys.
Each node uses this shape:
goal: Summarize notes
image: act
directory: .
executables: [ls, cat]
children:
  - goal: Inventory archived notes
    image: act
    directory: archive
    executables: [ls]
Omit children on leaves. Use act for work and think only for conversation. Directories are relative to the folder containing spec.md. Use the narrowest directories supported by the spec and a common ancestor for parent nodes. Do not guess paths. If a target is unknown, include a discovery task at the nearest known ancestor. Each child stays inside its parent directory and uses a subset of its parent's executables. Give parents the union needed by their children. Use [] for no executables. Think nodes may pass writes to Act children but cannot run them. For mutations include exact relative paths and literal content or replacement spans in the Act goal so it can derive handles. Available executables: ` + strings.Join(h.Names(), " ")
}

// Generate runs the embedded planner. Only the spec reader has filesystem access.
func Generate(dir string, propose Propose) (Tree, *images.Trace, error) {
	extra := []string{"plan"}
	planner, err := load(manifest, extra)
	if err != nil {
		return Tree{}, nil, err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return Tree{}, nil, err
	}
	r, err := boot(planner, dir, extra)
	if err != nil {
		return Tree{}, nil, err
	}
	trace := r.NewTrace()
	reader := node.Node{Directory: trace.Node.Directory}
	for _, name := range planner.Executables {
		if readonly.Allowed(name) {
			reader.Executables = append(reader.Executables, name)
		}
	}
	shell, err := readonly.Open(reader)
	if err != nil {
		return Tree{}, nil, err
	}
	defer shell.Close()
	exec := func(e node.Exec) node.Observation {
		if e.Argv[0] != "plan" {
			return shell.Exec(e)
		}
		if len(e.Argv) != 2 || strings.TrimSpace(e.Argv[1]) == "" {
			return node.Observation{Exit: 1, Stderr: "expected a nonempty spec.md"}
		}
		raw, err := propose(e.Argv[1])
		if err == nil {
			_, err = Load([]byte(raw))
		}
		if err != nil {
			return node.Observation{Exit: 1, Stderr: err.Error()}
		}
		return node.Observation{Stdout: raw}
	}
	result, err := trace.Record(r, program, images.Driver{Exec: exec})
	if err != nil {
		return Tree{}, trace, err
	}
	calls := trace.Turns[0].Calls
	for _, call := range calls {
		if call.Result.Exit != 0 {
			return Tree{}, trace, fmt.Errorf("%s: %s", call.Request.Argv[0], call.Result.Stderr)
		}
	}
	if result.End == nil || result.End.Kind != "done" || len(calls) == 0 || calls[len(calls)-1].Request.Argv[0] != "plan" {
		return Tree{}, trace, fmt.Errorf("planner did not finish: %+v", result.End)
	}
	answers := r.Snapshot().Returned
	if len(answers) != 1 {
		return Tree{}, trace, errors.New("expected one returned tree")
	}
	tree, err := Load([]byte(answers[0]))
	return tree, trace, err
}

// NewLoader registers the trusted planner separately from workspace YAML.
func NewLoader(newSession func() (Session, error)) Loader {
	return NewLoaderFor(capabilities.Readers(), newSession)
}
func NewLoaderFor(h capabilities.Human, newSession func() (Session, error)) Loader {
	runPlanner := func(inputs []string) (string, error) {
		if len(inputs) != 1 || filepath.Base(inputs[0]) != "spec.md" {
			return "", errors.New("usage: skyra-boot plan path/to/spec.md")
		}
		dir := filepath.Dir(inputs[0])
		tree, _, err := Generate(dir, func(md string) (string, error) {
			s, err := newSession()
			if err != nil {
				return "", err
			}
			defer s.Close()
			return s.Ask(prompt(h), md)
		})
		if err != nil {
			return "", err
		}
		if err := h.Check(tree.Executables); err != nil {
			return "", err
		}
		return save(dir, tree)
	}

	return Loader{human: h, NewSession: newSession, Registered: map[string]func([]string) (string, error){"plan": runPlanner}}
}

func save(dir string, t Tree) (string, error) {
	data, err := t.YAML()
	if err != nil {
		return "", err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "tree-*.yaml")
	if err != nil {
		return "", err
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
