// Package verification lets Think run native checks on held Act candidates.
package verification

import (
	_ "embed"
	"encoding/json"
	"os"
	"slices"
	"strings"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	rebuild "skyra/typesys-prototype/experiment/96-think-reconstruction"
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
	rebuild.Effects
	Native bool
}

func (e *Effects) Exec(req node.Exec) node.Observation {
	a := req.Argv
	if len(a) < 2 || a[0] != "conversion" || (a[1] != "verify" && a[1] != "build") {
		o := e.Effects.Exec(req)
		if o.Exit == 0 && slices.Equal(a, []string{"help", "conversion"}) {
			o.Stdout = strings.Replace(o.Stdout, "Only the human can start native verification, builds and source changes from the review.", help, 1)
			o.Stdout = strings.Replace(o.Stdout, "The human authorizes native tests, builds, source changes and runtime switches in Plan.", "The human controls native checks, source changes and runtime switches.", 1)
		}
		return o
	}
	fail := func(message string) node.Observation { return node.Observation{Exit: 1, Stderr: message} }
	if !e.Native {
		return fail("Native Go is off. The human can enable it beside the Think composer.")
	}
	if req.FlagCount != 0 || len(a) != 5 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return fail("expected a held candidate and tree read grants")
	}
	var in struct {
		TreeID                                            string `json:"tree_id"`
		Node, Revision, Branch, Head, Candidate, Verified string
		Checks                                            []reconstruction.Check
		Samples                                           *reconstruction.Samples
	}
	if json.Unmarshal([]byte(a[4]), &in) != nil || in.Candidate == "" || (a[1] == "build" && in.Verified == "") {
		return fail("missing candidate or verification")
	}
	s, rows, err := e.Rows(a[2], "")
	if err != nil {
		return fail(err.Error())
	}
	for _, row := range rows {
		if row.ID != in.Node {
			continue
		}
		q := reconstruction.Request{TreeID: in.TreeID, Branch: in.Branch, Head: in.Head, Node: in.Node, Revision: in.Revision, Candidate: in.Candidate, Verified: in.Verified}
		if !q.Reusable(s) {
			return fail("stale candidate, read the current tree and reconstruct again")
		}
		if a[1] == "build" && in.Head != s.Head {
			return fail("checkout changed, verify this candidate again before building")
		}
		root, err := os.OpenRoot(e.Node.Directory)
		if err != nil {
			return fail(err.Error())
		}
		defer root.Close()
		n := s.Project.Nodes[row.ID]
		original, err := project.Source(root, s.Project.Implementations[n.Implementation], "")
		if err != nil {
			return fail(err.Error())
		}

		report, err := reconstruction.Run(e.Context, root, a[1], q, nil)
		if err != nil {
			return fail(err.Error())
		}
		e.RefreshEvidence()
		status := report.VerificationOutcome()
		if a[1] == "build" {
			status = "built"
			report.Checks = in.Checks

		}
		raw, err := json.Marshal(map[string]any{"candidate_sha256": report.CandidateSHA, "intent_source": report.Source, "intent_reviewed": report.Reviewed, "warning": report.Warning, "samples": report.Samples, "counterexample": report.Counterexample, "type": "reconstruction", "tree_id": q.TreeID, "branch": q.Branch, "head": report.Head, "node": q.Node, "revision": q.Revision, "name": row.Name, "path": row.Path, "intent": row.Intent, "original": original, "candidate": report.Candidate, "status": status, "checks": report.Checks, "verified": report.Verified, "binary": report.Binary, "version": report.Version, "input_ref": a[3]})
		if err != nil {
			return fail(err.Error())
		}
		return node.Observation{Stdout: string(raw)}
	}
	return fail("candidate is outside the current focus, check the node and focus")
}

func Image(h capabilities.Human) images.Image {
	image := rebuild.Image(h)
	image.Source = "native_checks = True\n" + image.Source
	image.Suites["conversion"] = append(image.Suites["conversion"], "verify", "build")
	return image
}
