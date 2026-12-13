// Package reuse distinguishes portable candidates from checkout-bound checks.
package reuse

import (
	"slices"
	"strings"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	evidence "skyra/typesys-prototype/experiment/98-verification-evidence"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	image := Image(h)
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, image, capabilities.Command)
}

type Effects struct{ evidence.Effects }

func (e *Effects) Exec(req node.Exec) node.Observation {
	o := e.Effects.Exec(req)
	if o.Exit == 0 && slices.Equal(req.Argv, []string{"help", "conversion"}) {
		o.Stdout = strings.Replace(o.Stdout, "# Conversion · 98", "# Conversion · 99\n"+guide, 1)
	}
	return o
}

const guide = `99 adds fixture staging, candidate reuse, more standard library interfaces and grouped blockers. Inspect .diagnostic when present for compiler details.

A generated candidate follows the unchanged node on the same named branch. In verifications(row), .candidate_reusable means the candidate can be retested. A generated record stays current while reusable. For checks and builds, .current additionally requires the recorded Git commit. After HEAD changes, call verify on the existing candidate or check handle before building. A build also rechecks the staged input fingerprint. Detached checkouts require an exact commit.

Tests include sibling vectors, fixtures and testdata directories. Package tests and behavior checks report separately after compilation. Both must pass for a match. A package failure alone does not establish divergence. Act can use selected interfaces from strings, path/filepath, unicode and slices when the source file imports them.
`

func Image(h capabilities.Human) images.Image {
	image := evidence.Image(h)
	image.Source = "reusable_candidates = True\n" + image.Source
	return image
}
