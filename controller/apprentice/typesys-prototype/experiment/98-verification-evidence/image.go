// Package evidence makes conversion diagnostics discoverable in the Think image.
package evidence

import (
	_ "embed"
	"encoding/json"
	"slices"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	verification "skyra/typesys-prototype/experiment/97-think-verification"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

//go:embed help.md
var help string

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	image := Image(h)
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, image, capabilities.Command)
}

type Effects struct{ verification.Effects }

func (e *Effects) Exec(req node.Exec) node.Observation {
	a := req.Argv
	if len(a) >= 2 && a[0] == "conversion" && a[1] == "samples" {
		if len(a) != 3 || req.FlagCount != 0 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
			return node.Observation{Exit: 1, Stderr: "samples takes no arguments and requires tree read grants"}
		}
		data, err := json.Marshal(reconstruction.SamplePlan())
		if err != nil {
			return node.Observation{Exit: 1, Stderr: err.Error()}
		}
		return node.Observation{Stdout: string(data)}
	}
	o := e.Effects.Exec(req)
	if o.Exit == 0 && slices.Equal(a, []string{"help", "conversion"}) {
		o.Stdout = help
	}
	return o
}

func Image(h capabilities.Human) images.Image {
	image := verification.Image(h)
	image.Source = "verification_evidence = True\n" + image.Source
	image.Suites["conversion"] = append(image.Suites["conversion"], "blocked", "samples")
	return image
}
