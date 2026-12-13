// Package challenges asks a separate Act node for differential test inputs.
package challenges

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	approvals "skyra/typesys-prototype/experiment/103-pending-approvals"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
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
	image := approvals.Image(h)
	image.Source = "isolated_challenges = True\n" + image.Source
	image.Suites["conversion"] = append(slices.Clone(image.Suites["conversion"]), "challenge")
	return image
}

type Effects struct {
	approvals.Effects
	GenerateInputs reconstruction.Ask
}

const guide = `105 adds independent expectations. Use tools.conversion.challenge(row) to generate .cases with a typed expected value or unsure=true. For an existing input-only suite a fresh Act predicts exactly those inputs in order, without prior outputs. Verify again after upgrading. Inspect .samples.agreement_counts and .samples.challenge_results. Agreement keys name the two parties that agree (original_candidate, candidate_challenger or original_challenger), or all_agree, all_differ, unsure. The challenger interprets the intent and can be wrong. A prediction never approves a divergence. .samples.mismatches counts original vs candidate only. Each example has .source (base, probe or challenge).

104 introduced tools.conversion.challenge(row). Request this before verifying a reconstruction to test the saved contract independently. A fresh isolated Act receives only the function signature and intent. It returns adversarial cases. No source, candidate, dependencies, previous results or conversation are supplied. The writer cannot see the other Act's work. Think cannot supply input strings.

    suite = tools.conversion.challenge(row)
    candidate = tools.conversion.reconstruct(row)
    check = tools.conversion.verify(candidate)

Inspect suite.inputs or check.samples.challenges. Check .exit and .stderr before continuing. A suite is saved per node, signature and intent. Repeated calls reuse it. After an intent change request a new suite. Existing candidates for an unchanged node can be verified again. Standalone and batch comparisons automatically run saved challenges against both implementations. New suites invalidate prior checks. Only Native Go verification executes code. A match is limited to the inputs tested.
`

func (e *Effects) Exec(req node.Exec) node.Observation {
	a := req.Argv
	if len(a) < 2 || a[0] != "conversion" || a[1] != "challenge" {
		o := e.Effects.Exec(req)
		if o.Exit == 0 && slices.Equal(a, []string{capabilities.Command}) {
			o.Stdout = strings.Replace(o.Stdout, "Use reconstruct(node)", "Use challenge(node) for independent test inputs and reconstruct(node)", 1)
		}
		if o.Exit == 0 && slices.Equal(a, []string{"help", "conversion"}) {
			o.Stdout = strings.Replace(o.Stdout, "# Conversion · 103", "# Conversion · 105\n"+guide, 1)
		}
		return o
	}
	fail := func(msg string) node.Observation { return node.Observation{Exit: 1, Stderr: msg} }
	if len(a) != 4 || req.FlagCount != 0 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return fail("challenge requires a node and tree read grants")
	}
	s, rows, err := e.Rows(a[2], "")
	if err != nil {
		return fail(err.Error())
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
		suite, err := reconstruction.GenerateChallenge(e.Context, root, s, row.ID, e.GenerateInputs)
		if err != nil {
			return fail(err.Error())
		}
		raw, err := json.Marshal(map[string]any{"type": "challenge", "node": row.ID, "name": row.Name, "revision": row.Revision, "inputs": suite.Inputs, "cases": suite.Cases, "challenge_sha256": suite.Hash})
		if err != nil {
			return fail(err.Error())
		}
		return node.Observation{Stdout: string(raw)}
	}
	return fail("node unavailable in this focus, query tools.conversion.candidates()")
}
