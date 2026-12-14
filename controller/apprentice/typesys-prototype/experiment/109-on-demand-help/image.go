// Package guide supplies a small Think contract and grant-aware help pages.
package guide

import (
	"embed"
	"encoding/json"
	"slices"
	"strings"

	revisions "skyra/typesys-prototype/experiment/107-behavior-revisions"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

//go:embed think.star
var source string

//go:embed help/*.md
var pages embed.FS

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	image := Image(h)
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, image, capabilities.Command)
}

func Image(h capabilities.Human) images.Image {
	image := revisions.Image(h)
	image.Source = source
	return image
}

type Effects struct{ revisions.Effects }

// These names are documentation aliases. All operations still pass through
// their original runtime checks, including Native Go and human approval.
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

func (e *Effects) Exec(req node.Exec) node.Observation {
	a := req.Argv
	if len(a) == 1 && a[0] == capabilities.Command {
		o := e.Effects.Exec(req)
		var entries []capabilities.Entry
		if o.Exit == 0 && json.Unmarshal([]byte(o.Stdout), &entries) == nil {
			for i := range entries {
				if entries[i].Scope == "think" && entries[i].Name == "tree" {
					entries[i].Name = "project"
				}
				if entries[i].Scope == "think" && entries[i].Name == "conversion" {
					entries[i].Description = "Investigate, reconstruct and propose project changes for human review. Use tools.conversion.help()."
				}
			}
			raw, err := json.Marshal(entries)
			if err == nil {
				o.Stdout = string(raw)
			}
		}
		return o
	}
	if len(a) != 2 || a[0] != "help" || req.FlagCount != 0 {
		return e.Effects.Exec(req)
	}
	project := slices.Contains(e.Node.Executables, "ls") && slices.Contains(e.Node.Executables, "cat") && e.Human.Check([]string{"ls", "cat"}) == nil
	if a[1] == "index" {
		commands := append(slices.Clone(e.Node.Executables), capabilities.Command)
		slices.Sort(commands)
		text := "Bound commands · " + strings.Join(slices.Compact(commands), ", ") + `
For example, h=tools.help("context") then inspect(h.stdout). print() is silent. Read tools.NAME.help() for flags and examples. tools.capabilities() lists the human's planning catalog.
Use tools.help(topic) with one of these names
  library   Starlark handles, paths, flags, cd and program results
  context   hold, inspect, find, judge and paging
  runtime   live settings, limits and notify
  planning  executable plan format and revisions`
		if project {
			text += "\n  project   focus and workspace nodes via tools.project()\n  conversion   tools.conversion.help() for status, investigation, drafts and verification"
		}
		return node.Observation{Stdout: text}
	}
	name := topics[a[1]]
	if topic, ok := strings.CutPrefix(a[1], "conversion."); ok {
		name = conversionTopics[topic]
		if name == "" {
			return node.Observation{Exit: 1, Stderr: "unknown topic, use tools.conversion.help()"}
		}
	} else if name == "" {
		return e.Effects.Exec(req)
	}
	if !project && (name == "project" || strings.HasPrefix(a[1], "conversion")) {
		return node.Observation{Exit: 1, Stderr: "project and conversion require ls and cat"}
	}
	raw, err := pages.ReadFile("help/" + name + ".md")
	if err != nil {
		return node.Observation{Exit: 1, Stderr: err.Error()}
	}
	return node.Observation{Stdout: strings.TrimSpace(string(raw))}
}
