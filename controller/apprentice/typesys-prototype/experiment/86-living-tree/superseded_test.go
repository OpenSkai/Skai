package project

import "testing"

func TestSupersessionRequiresFullCoverage(t *testing.T) {
	change := func(id string) Change {
		return Change{Node: id, Revision: "before", ProposedID: "digest", Goal: "code", Source: &ImplementationReview{Intent: "goal", Status: "divergent"}}
	}
	draft := func() Draft {
		return Draft{TreeID: "tree", Branch: "main", Batch: "inputs", Changes: []Change{change("a"), change("b")}}
	}
	old := NewImplementationProposal(draft())
	for name, edit := range map[string]func(*Draft){
		"all":                func(d *Draft) { d.Changes = append(d.Changes, change("extra")) },
		"partial":            func(d *Draft) { d.Changes = d.Changes[:1] },
		"different code":     func(d *Draft) { d.Changes[0].Goal = "different" },
		"different intent":   func(d *Draft) { d.Changes[1].Source.Intent = "different" },
		"different revision": func(d *Draft) { d.Changes[0].Revision = "different" },
		"different branch":   func(d *Draft) { d.Branch = "different" },
		"different tree":     func(d *Draft) { d.TreeID = "different" },
	} {
		d := draft()
		edit(&d)
		for _, c := range d.Changes {
			c.Source.Status = "intentional"
		}
		p := NewImplementationProposal(d)
		saved := map[string]Commit{p.ID: {Proposal: p, Decision: Decision{ID: p.ID, Status: "accepted"}}}
		if got := supersedingCommit(&old, saved); (got == p.ID) != (name == "all") {
			t.Fatal(name, got)
		}
	}
}
