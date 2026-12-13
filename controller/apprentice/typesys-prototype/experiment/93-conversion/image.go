// Package conversion supplies the experiment 93 Think image.
package conversion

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
	image := Image(h)

	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, image, capabilities.Command)
}

func Image(h capabilities.Human) images.Image {
	image := catalog.Think(h)
	image.Source = source
	image.Suites = map[string][]string{"conversion": operations}
	return image
}
