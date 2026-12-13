// Package humanthink lets Think inspect human grants without acquiring them.
package humanthink

import (
	_ "embed"
	"slices"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	plan "skyra/typesys-prototype/experiment/80-plan-from-spec"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

//go:embed think.star
var source string

func Think(h capabilities.Human) images.Image {
	return images.Image{Name: "think", Source: source, Normalize: func(raw string) (string, error) {
		t, err := plan.Load([]byte(raw))
		if err != nil {
			return "", err
		}
		if err = h.Check(t.Executables); err != nil {
			return "", err
		}
		data, err := t.YAML()
		return string(data), err
	}}
}

// Only add the read-only catalog executable. The caller retains its original
// workspace grants for the shell and for history.
func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, Think(h), capabilities.Command)
}
