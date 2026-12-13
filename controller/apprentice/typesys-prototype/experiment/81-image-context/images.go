// Package contextimages binds context creation to trusted image source.
package contextimages

import (
	_ "embed"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
)

//go:embed images/human.star
var human string

//go:embed images/think.star
var think string

//go:embed images/act.star
var act string

func Human() images.Image { return images.Image{Name: "human", Source: human} }
func Think() images.Image { return images.Image{Name: "think", Source: think} }
func Act() images.Image   { return images.Image{Name: "act", Source: act} }
