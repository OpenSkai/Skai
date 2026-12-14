// Package revisions lets Think investigate a proposed contract before publication.
package revisions

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	decisions "skyra/typesys-prototype/experiment/106-decision-records"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, Image(h), capabilities.Command)
}
func Image(h capabilities.Human) images.Image {
	image := decisions.Image(h)
	image.Source = "behavior_revisions = True\n" + image.Source
	image.Suites["conversion"] = append(slices.Clone(image.Suites["conversion"]), "draft_revision")
	return image
}

type Effects struct{ decisions.Effects }

const stateGuide = `108 separates installation, verification and compatibility. status().implementations lists nodes with these fields. verifications(row).state reports the same for one node. summary.applied counts accepted code still installed on this branch by exact source digest. preserved and intentional describe its accepted transition. verified counts exact installed source with current successful evidence, including intentional changes. needs_verification counts applied nodes without that evidence. matched counts current matching candidates even when the installed source was only the baseline. Check verification_reason. Counts overlap. Superseded reviews leave pending automatically when an accepted commit covers all their node revisions, intents and code.
`
const guide = `107 adds combined behavior revisions. Investigate before proposing one commit. Use a row from tools.tree(). A draft persists across programs. Check each result's .exit and .stderr.

    d = tools.conversion.draft()
    d.set_intent(row, revised_intent)
    suite = d.challenge(row)
    candidate = d.reconstruct(row)
    check = d.verify(row)
    diff = d.compatibility(row)

Omit set_intent to use the current intent. To reuse an existing candidate against a current intent start with d.include(held(...)), then d.challenge(row) and d.verify(row). The isolated writer and challenger see the proposed contract independently. Native Go must be enabled for verification and publication. Inspect diff.preserved, diff.changed, check.samples and check.checks. A difference is never automatically authorized. Investigate each case and relevant callers, dependencies, history and tests. Use a decision only for cases its evidence explains.

    why = d.decision("Which spaces should change?", ["Normalize","Drop"], "Normalize", rationale, [check, callers], "high", node=row)
    d.allow_change(diff.changed[0], why)
    receipt = d.propose("Normalize spacing")

Repeat allow_change for each intended difference. Each case is bound to this candidate, node, intent and exact comparison. Reverification clears allowances. Fix unexpected differences before proposing. Repeat per node in the same Go module. One human approval applies intent, code and evidence together. A fully explained behavior change has status intentional, distinct from matched. Incomplete checks, failed package tests, constant original output and unexplained differences block approval. Ordinary intent-only and implementation-only drafts still work.
`

func (e *Effects) Exec(req node.Exec) node.Observation {
	a := req.Argv
	if len(a) < 2 || a[0] != "conversion" || !strings.HasPrefix(a[1], "draft_") {
		o := e.Effects.Exec(req)
		if o.Exit == 0 && slices.Equal(a, []string{"help", "conversion"}) {
			o.Stdout = strings.Replace(o.Stdout, "# Conversion · 106", "# Conversion · 108\n"+stateGuide+guide, 1)
			o.Stdout = strings.ReplaceAll(o.Stdout, "Keep intent edits in a separate draft.", "For combined revisions use the 107 workflow above.")
		}
		if o.Exit == 0 && slices.Equal(a, []string{capabilities.Command}) {
			raw, _, _ := strings.Cut(o.Stdout, "\nConversion investigations")
			var entries []capabilities.Entry
			if json.Unmarshal([]byte(raw), &entries) == nil {
				for i := range entries {
					if entries[i].Name == "conversion" {
						entries[i].Description += " Investigate callers, dependencies, tests and history. Draft and verify intent and behavior changes together. See tools.conversion.help()."
					}
				}
				b, _ := json.Marshal(entries)
				o.Stdout = string(b)
			}
		}
		return o
	}
	fail := func(msg string) node.Observation { return node.Observation{Exit: 1, Stderr: msg} }
	if len(a) != 4 || req.FlagCount != 0 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return fail("draft requires tree read grants")
	}
	op := strings.TrimPrefix(a[1], "draft_")
	if op == "verify" && !e.Native {
		return fail("enable Native Go to verify a draft")
	}
	var input struct {
		reconstruction.Request
		project.RevisionPlan
	}
	if json.Unmarshal([]byte(a[3]), &input) != nil {
		return fail("invalid draft")
	}
	s, rows, err := e.Rows(a[2], "")
	if err != nil {
		return fail(err.Error())
	}
	for _, row := range rows {
		if row.ID != input.Node {
			continue
		}
		if !input.Reusable(s) {
			return fail("stale draft, refresh the tree")
		}
		input.Head = s.Head
		root, err := os.OpenRoot(e.Node.Directory)
		if err != nil {
			return fail(err.Error())
		}
		defer root.Close()
		ask := e.Generate
		if op == "challenge" {
			ask = e.GenerateInputs
		}
		result, err := reconstruction.DraftStep(e.Context, root, s, input.Request, input.RevisionPlan, op, ask)
		if err != nil {
			return fail(err.Error())
		}
		raw, err := json.Marshal(result)
		if err != nil {
			return fail(err.Error())
		}
		return node.Observation{Stdout: string(raw)}
	}
	return fail("draft node outside focus")
}
