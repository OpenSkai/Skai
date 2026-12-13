// Package selective supplies the Think and isolated Judge images.
package selective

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

//go:embed original.star
var original string

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	return boot(n, h, source)
}

// Original boots the initial experiment 88 projection for exact journal replay.
func Original(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	return boot(n, h, original)
}

func boot(n node.Node, h capabilities.Human, src string) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	image := Image(h)
	image.Source = src
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, image, capabilities.Command)
}

func Image(h capabilities.Human) images.Image {
	image := catalog.Think(h)
	image.Source = source
	return image
}
