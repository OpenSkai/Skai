package studio

import (
	"encoding/json"
	"fmt"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	commits "skyra/typesys-prototype/experiment/94-tree-commits"
	"skyra/typesys-prototype/experiment/node"
	"strings"
)

type event struct {
	Delivered *[]string         `json:"delivered,omitempty"`
	Proposal  *project.Proposal `json:"proposal,omitempty"`
	Decision  *project.Decision `json:"decision,omitempty"`
	State     string            `json:"state,omitempty"`
	Context   *Context          `json:"context,omitempty"`
	Cwd       string            `json:"cwd,omitempty"`
	Origin    string            `json:"origin,omitempty"`
	Argv      []string          `json:"argv,omitempty"`
	Dropped   int               `json:"dropped,omitempty"`
	Kind      string            `json:"kind"`
	Text      string            `json:"text"`
	Exit      int               `json:"exit"`
	Output    string            `json:"output,omitempty"`
}

func execEvent(e node.Exec, result node.Observation) event {
	if len(e.Argv) == 5 && e.Argv[0] == "conversion" && (e.Argv[1] == "verify" || e.Argv[1] == "build") {
		var report struct {
			Name, Status string
			Checks       []struct {
				Name, Detail string
				Passed       bool
			}
		}
		if result.Exit == 0 && json.Unmarshal([]byte(result.Stdout), &report) == nil {
			var lines []string
			for _, c := range report.Checks {
				line := c.Name + " passed"
				if !c.Passed {
					line = c.Name + " failed\n" + c.Detail
				}
				lines = append(lines, line)
			}
			return event{Kind: "exec", Text: e.Argv[1] + " " + e.Argv[3] + " · " + report.Name + " · " + report.Status, Output: strings.Join(lines, "\n")}
		}
		e.Argv = []string{e.Argv[0], e.Argv[1], e.Argv[3]}
	}
	if len(e.Argv) == 4 && e.Argv[0] == "conversion" && e.Argv[1] == "reconstruct" && result.Exit == 0 {
		var v struct{ Name string }
		if json.Unmarshal([]byte(result.Stdout), &v) == nil {
			return event{Kind: "exec", Text: "Reconstructed " + v.Name, Output: "Act generated a candidate. Open the reconstruction on the reply to review it."}
		}
	}
	if len(e.Argv) == 4 && e.Argv[0] == "conversion" && strings.HasPrefix(e.Argv[1], "draft_") {
		e.Argv = e.Argv[:3]
	}
	if p := commits.Published(e, result); p != nil {
		return event{Kind: "tree_commit", Text: p.Message, Proposal: p}
	}
	if len(e.Argv) == 3 && e.Argv[0] == "conversion" && e.Argv[1] == "propose" {
		e.Argv = e.Argv[:2]
	}
	if len(e.Argv) == 4 && e.Argv[0] == "judge" {
		e.Argv = e.Argv[:3]
	}
	if len(e.Argv) >= 3 && (e.Argv[0] == "tree" || e.Argv[0] == "conversion") && result.Exit == 0 {
		var page struct{ Nodes []json.RawMessage }
		// Older journals stored the bare row array.
		if json.Unmarshal([]byte(result.Stdout), &page) == nil || json.Unmarshal([]byte(result.Stdout), &page.Nodes) == nil {
			if page.Nodes != nil {
				result.Stdout = fmt.Sprintf("%d project nodes held. See the reply context for full results.", len(page.Nodes))
			}
		}
	}
	return event{Kind: "exec", Cwd: e.Directory, Origin: result.Origin, Argv: e.Argv, Text: strings.Join(e.Argv, " "), Exit: result.Exit, Output: result.Stdout + result.Stderr}
}
