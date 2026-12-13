// Package thinktree gives Think a validated, revisable tree in its conversation.
package thinktree

import (
	_ "embed"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	plan "skyra/typesys-prototype/experiment/80-plan-from-spec"
)

//go:embed think.star
var source string

func Think() images.Image {
	return images.Image{Name: "think", Source: source, Normalize: normalize}
}

func normalize(raw string) (string, error) {
	tree, err := plan.Load([]byte(raw))
	if err != nil {
		return "", err
	}
	data, err := tree.YAML()
	return string(data), err
}
