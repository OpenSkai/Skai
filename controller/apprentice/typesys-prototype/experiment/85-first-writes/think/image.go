// Package think keeps the catalog and proposal checks from experiment 84.
package think

import (
	_ "embed"
	"slices"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	catalog "skyra/typesys-prototype/experiment/84-human-capabilities"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

//go:embed think.star
var source string

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	image := catalog.Think(h)
	image.Source = source
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, image, capabilities.Command)
}
