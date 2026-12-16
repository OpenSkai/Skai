// Package conversion is Studio's project and conversion service: project
// queries, investigations, reconstruction, challenges, verification, review
// proposals and help. It replaces the prototype's chain of nested experiment
// wrappers (88, 93, 94, 96–109) with one dispatch. Each operation's body is
// the prototype's own implementation, so its checks decide the same way.
package conversion

import (
	"context"
	"embed"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"skyra/system/image/studio/act"
	"skyra/system/runtime/executables/studio/manual"
	"skyra/system/runtime/executables/studio/spec"
	"skyra/system/runtime/executables/studio/writes"
	project "skyra/system/runtime/project"
	reconstruction "skyra/system/runtime/reconstruction/native"
)

// Command lists the Human's catalog. It is metadata and grants nothing.
const Command = "capabilities"

// Human is the Human column as the service sees it: the commands the person
// enabled. Authority comes from the kernel approval. The service reads it
// only for its catalog and its own argument checks.
type Human []string

func (h Human) Names() []string { return slices.Clone(h) }
func (h Human) Check(requested []string) error {
	for _, name := range requested {
		if !slices.Contains(h, name) {
			return fmt.Errorf("executable %q is outside the human's grants", name)
		}
	}
	return nil
}

type Entry struct {
	Description string            `json:"description,omitempty"`
	Scope       string            `json:"scope,omitempty"`
	Mutates     bool              `json:"mutates,omitempty"`
	Name        string            `json:"name"`
	Flags       map[string]string `json:"flags,omitempty"`
}

// list is the Human's catalog, sorted by name.
func (h Human) list() []Entry {
	names := slices.Clone(h)
	slices.Sort(names)
	entries := make([]Entry, 0, len(names))
	for _, name := range slices.Compact(names) {
		cmd, _ := spec.Lookup(name)
		doc, _ := manual.Lookup(name)
		entries = append(entries, Entry{Name: name, Description: doc.Description, Flags: cmd.Flags, Mutates: writes.IsWrite(name)})
	}
	return entries
}

// Service belongs to one request. It caches the project snapshot and
// evidence history for that request only.
type Service struct {
	Node    act.Entry
	Human   Human
	Context context.Context
	Native  bool
	// Ask runs the isolated judge. Generate writes candidates and
	// GenerateInputs writes challenges, each in a fresh session.
	Ask, Generate, GenerateInputs reconstruction.Ask
	// Pending returns this conversation's open proposals and held receipts.
	Pending func() (map[string]*project.Proposal, map[int]any, error)

	snapshot *project.Snapshot
	history  map[string][]reconstruction.Evidence
}

func (e *Service) RefreshEvidence() { e.history = nil }

var operations = []string{"status", "inspect", "missing_intents", "candidates", "verifications"}
var investigations = []string{"callers", "dependencies", "tests", "history"}

// Suites lists the conversion tools Think's selective context documents, in
// the order the prototype accumulated them.
func Suites() map[string][]string {
	return map[string][]string{"conversion": {"status", "inspect", "missing_intents", "candidates", "verifications", "draft", "reconstruct", "verify", "build", "blocked", "samples", "pending", "challenge", "callers", "dependencies", "tests", "history", "draft_revision"}}
}

func failure(err error) act.Observation { return act.Observation{Exit: 1, Stderr: err.Error()} }
func data(v any) act.Observation {
	raw, err := json.Marshal(v)
	if err != nil {
		return failure(err)
	}
	return act.Observation{Stdout: string(raw)}
}

func (e *Service) canRead() bool {
	return slices.Contains(e.Node.Executables, "ls") && slices.Contains(e.Node.Executables, "cat") && e.Human.Check([]string{"ls", "cat"}) == nil
}

func (e *Service) extensions() []Entry {
	names := []string{Command}
	if e.canRead() {
		names = append(names, "tree", "conversion")
	}
	var list []Entry
	for _, name := range names {
		doc, _ := manual.Lookup(name)
		list = append(list, Entry{Name: name, Description: doc.Description, Scope: "think"})
	}
	return list
}

// Exec dispatches one request. Unknown or malformed requests fail as the
// prototype's innermost service did.
func (e *Service) Exec(req act.Exec) act.Observation {
	a := req.Argv
	unknown := failure(fmt.Errorf("unknown or ungranted operation"))
	if len(a) == 0 || (req.FlagCount != 0 && a[0] != "conversion") {
		return failure(fmt.Errorf("invalid discovery request"))
	}
	switch a[0] {
	case Command:
		if len(a) != 1 || req.FlagCount != 0 {
			return failure(fmt.Errorf("capabilities takes no arguments"))
		}
		return e.capabilities()
	case "help":
		return e.help(req)
	case "judge", "tree":
		return e.query88(req)
	case "conversion":
		if len(a) < 2 {
			return unknown
		}
		switch op := a[1]; {
		case op == "pending":
			return e.pending(req)
		case op == "samples":
			return e.samples(req)
		case op == "reconstruct":
			return e.reconstruct(req)
		case op == "challenge":
			return e.challenge(req)
		case op == "verify" || op == "build":
			return e.verify(req)
		case op == "propose":
			var draft struct{ Implementations []json.RawMessage }
			if len(a) == 3 && json.Unmarshal([]byte(a[2]), &draft) == nil && draft.Implementations != nil {
				return e.proposeBatch(req)
			}
			if !publishing(a) {
				return unknown
			}
			return e.publish(req)
		case slices.Contains(investigations, op):
			return e.investigate(req)
		case strings.HasPrefix(op, "draft_"):
			return e.draft(req)
		}
		if req.FlagCount != 0 {
			return failure(fmt.Errorf("invalid discovery request"))
		}
		if !e.canRead() || len(a) < 3 || (!slices.Contains(operations, a[1]) && a[1] != "blocked") {
			return unknown
		}
		one := a[1] == "inspect" || a[1] == "verifications"
		if (one && len(a) != 4) || (!one && len(a) != 3) {
			return failure(fmt.Errorf("wrong arguments for conversion.%s, see tools.conversion.help()", a[1]))
		}
		return e.query(a[1], a[2], a[3:])
	}
	return unknown
}

// query88 serves the isolated judge and the project tree.
func (e *Service) query88(req act.Exec) act.Observation {
	var output string
	var err error
	switch {
	case len(req.Argv) == 4 && req.Argv[0] == "judge" && req.FlagCount == 0:
		output, err = Judge(req.Argv[3], req.Argv[2], e.Ask)
	case len(req.Argv) == 3 && req.Argv[0] == "tree" && req.FlagCount == 0 && slices.Contains(e.Node.Executables, "ls") && slices.Contains(e.Node.Executables, "cat"):
		output, err = e.tree(req.Argv[1], req.Argv[2])
	default:
		err = fmt.Errorf("invalid or ungranted Think effect")
	}
	if err != nil {
		return act.Observation{Exit: 1, Stderr: err.Error()}
	}
	return act.Observation{Stdout: output, Origin: e.Node.Directory}
}

// capabilities lists the Human's catalog and Think's extensions, with the
// final names and descriptions the prototype's help image presented.
func (e *Service) capabilities() act.Observation {
	entries := append(e.Human.list(), e.extensions()...)
	for i := range entries {
		if entries[i].Scope == "think" && entries[i].Name == "tree" {
			entries[i].Name = "project"
		}
		if entries[i].Scope == "think" && entries[i].Name == "conversion" {
			entries[i].Description = "Investigate, reconstruct and propose project changes for human review. Use tools.conversion.help()."
		}
	}
	return data(entries)
}

//go:embed help/*.md
var pages embed.FS

// Documentation aliases. Every operation still passes its own checks.
var topics = map[string]string{
	"context": "context", "inspect": "context", "hold": "context", "find": "context", "judge": "context",
	"planning": "planning", "plan": "planning", "library": "library", "handles": "library", "cd": "library",
	"runtime": "runtime", "limits": "runtime", "notify": "runtime",
	"project": "project", "tree": "project", "focus": "project",
	"conversion": "conversion",
}
var conversionTopics = map[string]string{
	"status": "status", "inspect": "status", "candidates": "status", "verifications": "status", "blocked": "status", "missing_intents": "status",
	"investigation": "investigation", "history": "investigation", "tests": "investigation", "dependencies": "investigation", "callers": "investigation",
	"draft": "draft", "decision": "draft", "pending": "draft", "propose": "draft", "include": "draft", "set_intent": "draft",
	"challenge": "verify", "reconstruct": "verify", "verify": "verify", "build": "verify",
	"compatibility": "compatibility", "allow_change": "compatibility",
}

func (e *Service) help(req act.Exec) act.Observation {
	a := req.Argv
	if len(a) != 2 || req.FlagCount != 0 {
		return failure(fmt.Errorf("unknown or ungranted operation"))
	}
	readable := e.canRead()
	if a[1] == "index" {
		commands := append(slices.Clone(e.Node.Executables), Command)
		slices.Sort(commands)
		text := "Bound commands · " + strings.Join(slices.Compact(commands), ", ") + `
For example, h=tools.help("context") then inspect(h.stdout). print() is silent. Read tools.NAME.help() for flags and examples. tools.capabilities() lists the human's planning catalog.
Use tools.help(topic) with one of these names
  library   Starlark handles, paths, flags, cd and program results
  context   hold, inspect, find, judge and paging
  runtime   live settings, limits and notify
  planning  executable plan format and revisions`
		if readable {
			text += "\n  project   focus and workspace nodes via tools.project()\n  conversion   tools.conversion.help() for status, investigation, drafts and verification"
		}
		return act.Observation{Stdout: text}
	}
	name := topics[a[1]]
	if topic, ok := strings.CutPrefix(a[1], "conversion."); ok {
		name = conversionTopics[topic]
		if name == "" {
			return act.Observation{Exit: 1, Stderr: "unknown topic, use tools.conversion.help()"}
		}
	} else if name == "" {
		// A command's manual page, for a command the Human enabled or a
		// Think extension.
		allowed := slices.Contains(e.Human, a[1])
		for _, entry := range e.extensions() {
			allowed = allowed || entry.Name == a[1]
		}
		if !allowed {
			return failure(fmt.Errorf("unknown or ungranted operation"))
		}
		doc, err := manual.Help(a[1])
		if err != nil {
			return failure(err)
		}
		return act.Observation{Stdout: doc}
	}
	if !readable && (name == "project" || strings.HasPrefix(a[1], "conversion")) {
		return act.Observation{Exit: 1, Stderr: "project and conversion require ls and cat"}
	}
	raw, err := pages.ReadFile("help/" + name + ".md")
	if err != nil {
		return act.Observation{Exit: 1, Stderr: err.Error()}
	}
	return act.Observation{Stdout: strings.TrimSpace(string(raw))}
}
