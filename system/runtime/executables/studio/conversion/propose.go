// Code ported from the prototype conversion chain. See service.go.
package conversion

import (
	"encoding/json"
	"os"
	"slices"

	"skyra/system/image/studio/act"
	project "skyra/system/runtime/project"
	reconstruction "skyra/system/runtime/reconstruction/native"
)

type receipt struct {
	Proposal *project.Proposal `json:"proposal"`
	ID       string            `json:"id"`
	Status   string            `json:"status"`
	Count    int               `json:"count"`
	Added    int               `json:"added"`
	Revised  int               `json:"revised"`
}

func publishing(a []string) bool { return len(a) == 3 && a[0] == "conversion" && a[1] == "propose" }
func Published(e act.Exec, result act.Observation) *project.Proposal {
	if !publishing(e.Argv) || result.Exit != 0 {
		return nil
	}
	var v receipt
	if json.Unmarshal([]byte(result.Stdout), &v) != nil {
		return nil
	}
	return v.Proposal
}
func (e *Service) publish(req act.Exec) act.Observation {
	a := req.Argv
	if req.FlagCount != 0 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return act.Observation{Exit: 1, Stderr: "missing tree read grants"}
	}
	fail := func(err error) act.Observation { return act.Observation{Exit: 1, Stderr: err.Error()} }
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
	return act.Observation{Stdout: string(raw)}
}

func (e *Service) proposeBatch(req act.Exec) act.Observation {
	a := req.Argv
	var input struct {
		Decisions       []project.DecisionRecord
		Message, Focus  string
		Implementations []struct {
			Plan                                         *project.RevisionPlan
			TreeID                                       string `json:"tree_id"`
			Node, Revision, Branch, Head, Candidate, Ref string
		}
	}
	// Anything other than an implementation batch is an intent draft.
	if len(a) != 3 || json.Unmarshal([]byte(a[2]), &input) != nil || input.Implementations == nil {
		return e.publish(req)
	}
	fail := func(msg string) act.Observation { return act.Observation{Exit: 1, Stderr: msg} }
	if !e.Native {
		return fail("Native Go is off. Enable it in Think to verify an implementation batch.")
	}
	if req.FlagCount != 0 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return fail("missing tree read grants")
	}
	s, rows, err := e.Rows(input.Focus, "")
	if err != nil {
		return fail(err.Error())
	}
	visible := map[string]bool{}
	for _, row := range rows {
		visible[row.ID] = true
	}
	d := project.Draft{Records: input.Decisions, TreeID: s.Project.ID, TreeRevision: s.Project.Revision, Branch: s.Branch, Head: s.Head, Message: input.Message}
	for _, item := range input.Implementations {
		q := reconstruction.Request{TreeID: item.TreeID, Node: item.Node, Revision: item.Revision, Branch: item.Branch, Head: item.Head}
		if !visible[q.Node] || !q.Reusable(s) {
			return fail("stale implementation or outside focus: " + item.Ref)
		}
		d.Changes = append(d.Changes, project.Change{Node: q.Node, Revision: q.Revision, Goal: item.Candidate, Source: &project.ImplementationReview{Ref: item.Ref, Plan: item.Plan}})
	}
	root, err := os.OpenRoot(e.Node.Directory)
	if err != nil {
		return fail(err.Error())
	}
	defer root.Close()
	p, err := reconstruction.VerifyBatch(e.Context, root, s, d)
	if err != nil {
		return fail(err.Error())
	}
	status := "pending"
	results := []map[string]string{}
	for _, c := range p.Changes {
		if !c.Source.Ready() {
			status = "blocked"
		}
		results = append(results, map[string]string{"ref": c.Source.Ref, "name": c.Name, "status": c.Source.Status, "details": c.Source.Details})
	}
	data, err := json.Marshal(map[string]any{"proposal": p, "id": p.ID, "count": len(results), "status": status, "results": results})
	if err != nil {
		return fail(err.Error())
	}
	return act.Observation{Stdout: string(data)}
}
