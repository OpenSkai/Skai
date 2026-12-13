// Package references exposes the conversation's data bindings to Studio.
package references

import (
	_ "embed"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
)

//go:embed think.star
var think string

func Think() images.Image { return images.Image{Name: "think", Source: think} }
