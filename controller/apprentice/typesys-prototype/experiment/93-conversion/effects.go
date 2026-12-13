package conversion

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"slices"

	selective "skyra/typesys-prototype/experiment/88-selective-context"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/manual"
	"skyra/typesys-prototype/experiment/node"
)

//go:embed help.md
var help string

var operations = []string{"status", "inspect", "missing_intents", "candidates", "verifications"}

type Effects struct {
	selective.Effects
	Human   capabilities.Human
	Catalog func(capabilities.Human, node.Exec) node.Observation
	history map[string][]reconstruction.Evidence
}

func (e *Effects) RefreshEvidence() { e.history = nil }
func (e *Effects) canRead() bool {
	return slices.Contains(e.Node.Executables, "ls") && slices.Contains(e.Node.Executables, "cat") && e.Human.Check([]string{"ls", "cat"}) == nil
}
func (e *Effects) extensions() []capabilities.Entry {
	names := []string{capabilities.Command}
	if e.canRead() {
		names = append(names, "tree", "conversion")
	}
	var list []capabilities.Entry
	for _, name := range names {
		doc, _ := manual.Lookup(name)
		if name == "conversion" {
			doc.Description = "Convert a repository into a Skyra program. Inspect scope, intent coverage, reconstruction candidates and verification history."
		}
		list = append(list, capabilities.Entry{Name: name, Description: doc.Description, Scope: "think"})
	}
	return list
}
func failure(err error) node.Observation { return node.Observation{Exit: 1, Stderr: err.Error()} }
func data(v any) node.Observation {
	raw, err := json.Marshal(v)
	if err != nil {
		return failure(err)
	}
	return node.Observation{Stdout: string(raw)}
}
func (e *Effects) Exec(req node.Exec) node.Observation {
	if len(req.Argv) == 0 || req.FlagCount != 0 {
		return failure(fmt.Errorf("invalid discovery request"))
	}
	a := req.Argv
	switch a[0] {
	case capabilities.Command:
		catalog := e.Catalog
		if catalog == nil {
			catalog = capabilities.Human.Exec
		}
		o := catalog(e.Human, req)
		if o.Exit != 0 {
			return o
		}
		var entries []capabilities.Entry
		if err := json.Unmarshal([]byte(o.Stdout), &entries); err != nil {
			return failure(err)
		}
		return data(append(entries, e.extensions()...))
	case "help":
		if len(a) != 2 {
			break
		}
		allowed := slices.Contains(e.Human.Names(), a[1])
		for _, entry := range e.extensions() {
			allowed = allowed || entry.Name == a[1]
		}
		if !allowed {
			break
		}
		if a[1] == "conversion" {
			return node.Observation{Stdout: help}
		}
		doc, err := manual.Help(a[1])
		if err != nil {
			return failure(err)
		}
		return node.Observation{Stdout: doc}
	case "conversion":
		if !e.canRead() || len(a) < 3 || (!slices.Contains(operations, a[1]) && a[1] != "blocked") {
			break
		}
		one := a[1] == "inspect" || a[1] == "verifications"
		if (one && len(a) != 4) || (!one && len(a) != 3) {
			return failure(fmt.Errorf("wrong arguments for conversion.%s, see tools.conversion.help()", a[1]))
		}
		return e.query(a[1], a[2], a[3:])
	case "tree", "judge":
		return e.Effects.Exec(req)
	}
	return failure(fmt.Errorf("unknown or ungranted operation"))
}

type row struct {
	IneligibleReason string `json:"ineligible_reason"`
	Reviewed         bool   `json:"intent_reviewed"`
	selective.Row
	Eligible bool `json:"eligible"`
}
type record struct {
	reconstruction.Evidence
	Current bool `json:"current"`
}

func (e *Effects) query(op, scope string, args []string) node.Observation {
	snapshot, rows, err := e.Rows(scope, "")
	if err != nil {
		return failure(err)
	}
	p := &snapshot.Project
	r, err := os.OpenRoot(e.Node.Directory)
	if err != nil {
		return failure(err)
	}
	defer r.Close()
	if e.history == nil {
		e.history, err = reconstruction.ReadEvidence(r, p.ID)
		if err != nil {
			return failure(err)
		}
	}
	result := map[string]any{"tree_id": p.ID, "revision": p.Revision, "branch": snapshot.Branch, "head": snapshot.Head, "focus": scope, "imported": snapshot.Base != ""}
	counts := map[string]int{"nodes": len(rows), "responsibilities": 0, "documented": 0, "human_reviewed": 0, "missing_intents": 0, "unfilled": 0, "candidates": 0, "reconstructed": 0, "matched": 0, "divergent": 0, "failed": 0, "historical_only": 0}
	selected := []row{}
	blockers := map[string]int{}
	for _, n := range rows {
		if len(args) > 0 && n.ID != args[0] {
			continue
		}
		responsibility := n.Kind != "directory" && n.Kind != "package" && n.Kind != "file"
		if op == "missing_intents" && (!responsibility || n.Intent != "") {
			continue
		}
		reason := reconstruction.IneligibleReason(r, snapshot, n.ID)
		eligible := reason == ""
		if op == "blocked" && (!responsibility || eligible) {
			continue
		}
		if op == "status" && responsibility && !eligible {
			blockers[reason]++
		}
		if op == "candidates" && !eligible {
			continue
		}
		if op == "status" && responsibility {
			counts["responsibilities"]++
			if n.Intent == "" {
				counts["missing_intents"]++
			} else {
				counts["documented"]++
				if n.IntentSource == "human" || n.IntentSource == "think" {
					counts["human_reviewed"]++
				}
			}
			if n.Missing {
				counts["unfilled"]++
			}
			if eligible {
				counts["candidates"]++
			}
		}
		if op == "verifications" || op == "status" {
			records := []record{}
			seen := map[string]bool{}
			for _, ev := range e.history[n.ID] {
				current := ev.Revision == n.Revision && ev.Branch == snapshot.Branch && (ev.Branch != "" || ev.Head == snapshot.Head)
				if current {
					seen[ev.Outcome] = true
				}
				records = append(records, record{ev, current})
			}
			if op == "verifications" {
				result["records"] = records
				return data(result)
			}
			if len(records) > 0 && len(seen) == 0 {
				counts["historical_only"]++
			}
			if seen["generated"] {
				counts["reconstructed"]++
			}
			for _, k := range []string{"matched", "divergent", "failed"} {
				if seen[k] {
					counts[k]++
				}
			}
			continue
		}
		selected = append(selected, row{Row: n, Eligible: eligible, IneligibleReason: reason, Reviewed: reconstruction.IntentReview(n.IntentSource).Reviewed})
	}
	if len(args) > 0 && len(selected) == 0 {
		return failure(fmt.Errorf("node unavailable in this focus, query the current tree"))
	}
	if op == "status" {
		result["summary"] = counts
		result["blockers"] = blockers
	} else {
		result["nodes"] = selected
	}
	return data(result)
}
