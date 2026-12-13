// Package rebuild lets Think request isolated candidate generation.
package rebuild

import (
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"slices"
	"strings"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	commits "skyra/typesys-prototype/experiment/94-tree-commits"
	conversation "skyra/typesys-prototype/experiment/95-conversation"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

//go:embed help.md
var help string

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	image := Image(h)
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, image, capabilities.Command)
}

type Effects struct {
	commits.Effects
	Context  context.Context
	Generate reconstruction.Ask
}

func (e *Effects) Exec(req node.Exec) node.Observation {
	a := req.Argv
	if len(a) < 2 || a[0] != "conversion" || a[1] != "reconstruct" {
		o := e.Effects.Exec(req)
		if o.Exit == 0 && slices.Equal(a, []string{"help", "conversion"}) {
			o.Stdout = strings.Replace(o.Stdout, "The human starts reconstruction and authorizes", "Think can request reconstruction. The human authorizes", 1)
			o.Stdout = strings.Replace(o.Stdout, "This suite only reads.", help, 1)
		}
		if o.Exit == 0 && slices.Equal(a, []string{capabilities.Command}) {
			var entries []capabilities.Entry
			if json.Unmarshal([]byte(o.Stdout), &entries) == nil {
				for i := range entries {
					if entries[i].Name == "conversion" {
						entries[i].Description += " Use reconstruct(node) to generate a reviewable Go candidate with isolated Act."
					}
				}
				raw, err := json.Marshal(entries)
				if err == nil {
					o.Stdout = string(raw)
				}
			}
		}
		return o
	}
	fail := func(message string) node.Observation { return node.Observation{Exit: 1, Stderr: message} }
	if req.FlagCount != 0 || len(a) != 4 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return fail("reconstruct requires a node and tree read grants")
	}
	s, rows, err := e.Rows(a[2], "")
	if err != nil {
		return fail(err.Error())
	}
	if s.Base == "" {
		return fail("import the project in Plan first")
	}
	for _, row := range rows {
		if row.ID != a[3] {
			continue
		}
		root, err := os.OpenRoot(e.Node.Directory)
		if err != nil {
			return fail(err.Error())
		}
		defer root.Close()
		n := s.Project.Nodes[row.ID]
		if reason := reconstruction.IneligibleReason(root, s, row.ID); reason != "" {
			return fail(reason + ". Use tools.conversion.candidates() for eligible Go functions in focus")
		}
		original, err := project.Source(root, s.Project.Implementations[n.Implementation], "")
		if err != nil {
			return fail(err.Error())
		}
		q := reconstruction.Request{TreeID: s.Project.ID, Branch: s.Branch, Head: s.Head, Node: row.ID, Revision: n.Revision}
		report, err := reconstruction.Run(e.Context, root, "reconstruct", q, e.Generate)
		if err != nil {
			return fail(err.Error())
		}
		e.RefreshEvidence()
		raw, err := json.Marshal(map[string]any{"candidate_sha256": report.CandidateSHA, "intent_source": row.IntentSource, "intent_reviewed": report.Reviewed, "warning": report.Warning, "type": "reconstruction", "tree_id": q.TreeID, "branch": q.Branch, "head": q.Head, "node": q.Node, "revision": q.Revision, "name": row.Name, "path": row.Path, "intent": row.Intent, "original": original, "candidate": report.Candidate, "status": "generated"})
		if err != nil {
			return fail(err.Error())
		}
		return node.Observation{Stdout: string(raw)}
	}
	return fail("node unavailable in this focus, query tools.conversion.candidates()")
}

func Image(h capabilities.Human) images.Image {
	image := conversation.Image(h)
	image.Source = "reconstruction = True\n" + image.Source
	image.Suites["conversion"] = append(image.Suites["conversion"], "reconstruct")
	return image
}
