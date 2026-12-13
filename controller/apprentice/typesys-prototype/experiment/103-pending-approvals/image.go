// Package approvals gives Think a conversation-scoped list of batch reviews.
package approvals

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	batches "skyra/typesys-prototype/experiment/101-implementation-commits"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	reuse "skyra/typesys-prototype/experiment/99-reusable-candidates"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func Boot(n node.Node, h capabilities.Human) (*images.Runtime, error) {
	if err := h.Check(n.Executables); err != nil {
		return nil, err
	}
	n.Executables = append(slices.Clone(n.Executables), capabilities.Command)
	return images.Boot(n, Image(h), capabilities.Command)
}
func Image(h capabilities.Human) images.Image {
	image := reuse.Image(h)
	lines := strings.Split(image.Source, "\n")
	for i, line := range lines {
		if strings.Contains(line, "proposal=propose_intent(") {
			lines[i] = "- Request human approval in Think only through tools.conversion.draft(), including a single change. Use d.set_intent(row,text) or d.include(candidate), then d.propose(message). Use tools.conversion.pending() before listing outstanding approvals. Cite receipt references. Verification results are evidence. See tools.conversion.help()."
		}
	}
	image.Source = "coverage_gate = True\npending_approvals = True\n" + strings.Join(lines, "\n")
	image.Suites["conversion"] = append(slices.Clone(image.Suites["conversion"]), "pending")
	return image
}

type Effects struct {
	batches.Effects
	Pending func() (map[string]*project.Proposal, map[int]any, error)
}

const guide = `Ineligible nodes retain their history but do not contribute current outcomes. Check inactive_reason for the blocker. Summary counts refer to nodes, including failed.

103 collects open approvals above the Think composer. Use tools.conversion.pending() to get .proposals for this conversation across all turns, newest first. Each entry includes .ref (the receipt), .id, .message, .kind, .names and .status. Blocked reviews cannot be accepted. Do not list them as awaiting approval. Cite a receipt to open the review and a candidate or verification to inspect evidence. A human can reverify unchanged implementations against an updated module in the same review. Request even one change through a draft. Never ask for approval of a verification handle.
`

func (e *Effects) Exec(req node.Exec) node.Observation {
	a := req.Argv
	if len(a) < 2 || a[0] != "conversion" || a[1] != "pending" {
		o := e.Effects.Exec(req)
		if o.Exit == 0 && slices.Equal(a, []string{"help", "conversion"}) {
			o.Stdout = strings.Replace(o.Stdout, "# Conversion · 102", "# Conversion · 103\n"+guide, 1)
			o.Stdout = strings.Replace(o.Stdout, "For one suggestion use propose_intent(row, text). ", "", 1)
		}
		return o
	}
	if len(a) != 3 || req.FlagCount != 0 || e.Pending == nil || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return node.Observation{Exit: 1, Stderr: "pending takes no arguments and requires tree read grants"}
	}
	open, held, err := e.Pending()
	if err != nil {
		return node.Observation{Exit: 1, Stderr: err.Error()}
	}
	refs := map[string]int{}
	for n, v := range held {
		m, _ := v.(map[string]any)
		argv, _ := m["argv"].([]any)
		if len(argv) == 2 && argv[0] == "conversion" && argv[1] == "propose" {
			if id, ok := m["id"].(string); ok {
				refs[id] = n
			}
		}
	}
	ids := make([]string, 0, len(open))
	for id := range open {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		if refs[a] == refs[b] {
			return strings.Compare(a, b)
		}
		return refs[b] - refs[a]
	})
	rows := []map[string]any{}
	for _, id := range ids {
		p := open[id]
		kind, status, ref := "intent", "pending", ""
		if p.Batch != "" {
			kind = "implementation"
		}
		if refs[id] != 0 {
			ref = fmt.Sprintf("$%d", refs[id])
		}
		names := []string{}
		for _, c := range p.Changes {
			names = append(names, c.Name)
			if c.Source != nil && !c.Source.Ready() {
				status = "blocked"
			}
		}
		rows = append(rows, map[string]any{"id": id, "ref": ref, "kind": kind, "message": p.Message, "names": names, "status": status})
	}
	data, _ := json.Marshal(map[string]any{"proposals": rows, "count": len(rows)})
	return node.Observation{Stdout: string(data)}
}
