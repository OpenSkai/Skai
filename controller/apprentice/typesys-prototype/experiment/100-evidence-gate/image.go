// Package gate adds verification coverage guidance to the conversion suite.
package gate

import (
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	reuse "skyra/typesys-prototype/experiment/99-reusable-candidates"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
	"slices"
	"strings"
)

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	image := reuse.Image(h)
	image.Source = "coverage_gate = True\n" + image.Source
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, image, capabilities.Command)
}

type Effects struct{ reuse.Effects }

func (e *Effects) Exec(req node.Exec) node.Observation {
	o := e.Effects.Exec(req)
	if o.Exit == 0 && slices.Equal(req.Argv, []string{"help", "conversion"}) {
		o.Stdout = strings.Replace(o.Stdout, "# Conversion · 99", "# Conversion · 100\n"+guide, 1)
	}
	return o
}

const guide = `100 checks host build constraints and adds literal probes. samples() describes the base suite. A verification's .samples.probes lists additional inputs derived from original code and intent. Inspect .samples.original_varied on completed comparisons. When all outputs agree but the original never varied, the outcome is inconclusive. Report the coverage gap. Do not build or apply. Even varied samples cannot establish equivalence for every input.

Compare .candidate_sha256 with verification and build records to trace a candidate. Records marked legacy_evidence lack the current coverage guarantee. Reverify existing candidates before relying on those results. Escaped output distinguishes invalid bytes from Unicode replacement characters.
`
