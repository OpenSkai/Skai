// Package commits adds human review of batches of intents to the conversion suite.
package commits

import (
	_ "embed"
	"encoding/json"
	"slices"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	conversion "skyra/typesys-prototype/experiment/93-conversion"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

//go:embed help.md
var help string

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, Image(h), capabilities.Command)
}
func Image(h capabilities.Human) images.Image {
	image := conversion.Image(h)
	image.Source = "tree_commits = True\n" + image.Source
	image.Suites["conversion"] = append(slices.Clone(image.Suites["conversion"]), "draft")
	return image
}

type Effects struct{ conversion.Effects }
type receipt struct {
	Proposal *project.Proposal `json:"proposal"`
	ID       string            `json:"id"`
	Status   string            `json:"status"`
	Count    int               `json:"count"`
	Added    int               `json:"added"`
	Revised  int               `json:"revised"`
}

func publishing(a []string) bool { return len(a) == 3 && a[0] == "conversion" && a[1] == "propose" }
func Published(e node.Exec, result node.Observation) *project.Proposal {
	if !publishing(e.Argv) || result.Exit != 0 {
		return nil
	}
	var v receipt
	if json.Unmarshal([]byte(result.Stdout), &v) != nil {
		return nil
	}
	return v.Proposal
}
func (e *Effects) Exec(req node.Exec) node.Observation {
	a := req.Argv
	if !publishing(a) {
		o := e.Effects.Exec(req)
		if o.Exit == 0 && slices.Equal(a, []string{"help", "conversion"}) {
			o.Stdout += "\n" + help
		}
		return o
	}
	if req.FlagCount != 0 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return node.Observation{Exit: 1, Stderr: "missing tree read grants"}
	}
	fail := func(err error) node.Observation { return node.Observation{Exit: 1, Stderr: err.Error()} }
	var d project.Draft
	if err := json.Unmarshal([]byte(a[2]), &d); err != nil {
		return fail(err)
	}
	s, _, err := e.Rows(".", "")
	if err != nil {
		return fail(err)
	}
	p, err := project.NewProposal(s, d)
	if err != nil {
		return fail(err)
	}
	v := receipt{Proposal: &p, ID: p.ID, Status: "pending", Count: len(p.Changes)}
	for _, c := range p.Changes {
		if c.PreviousID == "" {
			v.Added++
		} else {
			v.Revised++
		}
	}
	raw, err := json.Marshal(v)
	if err != nil {
		return fail(err)
	}
	return node.Observation{Stdout: string(raw)}
}
