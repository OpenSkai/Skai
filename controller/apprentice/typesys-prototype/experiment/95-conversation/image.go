// Package conversation lets Think resume on a review decision.
package conversation

import (
	_ "embed"
	"slices"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	commits "skyra/typesys-prototype/experiment/94-tree-commits"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

//go:embed think.star
var source string

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	image := Image(h)
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, image, capabilities.Command)
}

func Image(h capabilities.Human) images.Image {
	image := commits.Image(h)
	image.Source = source
	return image
}
