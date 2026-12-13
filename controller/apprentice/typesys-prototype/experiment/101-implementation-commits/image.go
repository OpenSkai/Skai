// Package batches publishes one reviewed set of implementation changes.
package batches

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	gate "skyra/typesys-prototype/experiment/100-evidence-gate"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	"skyra/typesys-prototype/experiment/node"
)

type Effects struct{ gate.Effects }

const guide = `102 links accepted implementations to their Skyra commit. summary.reconstructed counts each node in focus once if it has a generated candidate for its current revision on this branch. Applying a candidate can change the revision, moving the generation record into history while the new revision counts as applied and matched. An apply record has outcome applied, commit_id for batches, previous_revision and the resulting revision. A current applied match counts once in both summary.applied and summary.matched. Check inactive_reason on historical records. summary.legacy_matches counts reusable old matches needing modern coverage without a current match, divergence or inconclusive verdict. Verify accepts uncommitted source. Git HEAD is the checkout base. After HEAD moves, verify again. Build still needs a separate verified candidate against the exact inputs.

101 adds implementation commits. For a group of related changes use one draft across programs or turns. Include whole held reconstruction or verification results, including divergences. The last attempt per node wins.

    d = tools.conversion.draft()
    d.include(held(311))
    d.include(held(312))
    receipt = d.propose("Reconstruct utility functions")

Use the actual references for this task. Keep intent edits in a separate draft. With Native Go enabled, propose stages one Go module and runs package and behavior tests with all changes together. Check .exit and .stderr. Success freezes the draft and publishes one chat review. Inspect .results for each outcome. Blocked batches are inspectable but cannot be accepted. Use a new draft to revise. Only the human accepts source changes. No Git commit, build or runtime switch is implied.

Verification now counts all .samples.mismatches and keeps up to three .samples.examples. .samples.original_varied is null for incomplete comparisons.
`

func (e *Effects) Exec(req node.Exec) node.Observation {
	a := req.Argv
	var input struct {
		Decisions       []project.DecisionRecord
		Message, Focus  string
		Implementations []struct {
			Plan                                         *project.RevisionPlan
			TreeID                                       string `json:"tree_id"`
			Node, Revision, Branch, Head, Candidate, Ref string
		}
	}
	if len(a) != 3 || a[0] != "conversion" || a[1] != "propose" || json.Unmarshal([]byte(a[2]), &input) != nil || input.Implementations == nil {
		o := e.Effects.Exec(req)
		if o.Exit == 0 && slices.Equal(a, []string{"help", "conversion"}) {
			o.Stdout = strings.Replace(o.Stdout, "# Conversion · 100", "# Conversion · 102\n"+guide, 1)
		}
		return o
	}
	fail := func(msg string) node.Observation { return node.Observation{Exit: 1, Stderr: msg} }
	if !e.Native {
		return fail("Native Go is off. Enable it in Think to verify an implementation batch.")
	}
	if req.FlagCount != 0 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return fail("missing tree read grants")
	}
	s, rows, err := e.Rows(input.Focus, "")
	if err != nil {
		return fail(err.Error())
	}
	visible := map[string]bool{}
	for _, row := range rows {
		visible[row.ID] = true
	}
	d := project.Draft{Records: input.Decisions, TreeID: s.Project.ID, TreeRevision: s.Project.Revision, Branch: s.Branch, Head: s.Head, Message: input.Message}
	for _, item := range input.Implementations {
		q := reconstruction.Request{TreeID: item.TreeID, Node: item.Node, Revision: item.Revision, Branch: item.Branch, Head: item.Head}
		if !visible[q.Node] || !q.Reusable(s) {
			return fail("stale implementation or outside focus: " + item.Ref)
		}
		d.Changes = append(d.Changes, project.Change{Node: q.Node, Revision: q.Revision, Goal: item.Candidate, Source: &project.ImplementationReview{Ref: item.Ref, Plan: item.Plan}})
	}
	root, err := os.OpenRoot(e.Node.Directory)
	if err != nil {
		return fail(err.Error())
	}
	defer root.Close()
	p, err := reconstruction.VerifyBatch(e.Context, root, s, d)
	if err != nil {
		return fail(err.Error())
	}
	status := "pending"
	results := []map[string]string{}
	for _, c := range p.Changes {
		if !c.Source.Ready() {
			status = "blocked"
		}
		results = append(results, map[string]string{"ref": c.Source.Ref, "name": c.Name, "status": c.Source.Status, "details": c.Source.Details})
	}
	data, err := json.Marshal(map[string]any{"proposal": p, "id": p.ID, "count": len(results), "status": status, "results": results})
	if err != nil {
		return fail(err.Error())
	}
	return node.Observation{Stdout: string(data)}
}
