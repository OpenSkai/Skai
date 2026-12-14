// Package observation allows Think to inspect local data without creating references.
package observation

import (
	guide "skyra/typesys-prototype/experiment/109-on-demand-help"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
	"slices"
)

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	image := guide.Image(h)
	image.Source = "local_inspection = True\n" + image.Source
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, image, capabilities.Command)
}
