package approvals

import (
	"context"
	"errors"
	"os"
	"testing"

	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
)

func TestTwoApprovalsInOneModule(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for name, src := range map[string]string{
		"go.mod": "module sample\ngo 1.25\n",
		"one.go": "package sample\n// One counts bytes.\nfunc One(s string) int{return len(s)}\n",
		"two.go": "package sample\n// Two counts bytes.\nfunc Two(s string) int{return len(s)}\n",
	} {
		if err := r.WriteFile(name, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := project.Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(r, s)
	if err != nil {
		t.Fatal(err)
	}
	var proposals []project.Proposal
	for id, n := range s.Project.Nodes {
		if n.Kind != "function" {
			continue
		}
		change := project.Change{Node: id, Revision: n.Revision, Goal: "func " + n.Name + "(s string) int { return len([]byte(s)) }", Source: &project.ImplementationReview{Ref: "$7"}}
		p, err := reconstruction.VerifyBatch(context.Background(), r, &s, project.Draft{TreeID: s.Project.ID, TreeRevision: s.Project.Revision, Changes: []project.Change{change}, Message: n.Name})
		if err != nil {
			t.Fatal(err)
		}
		proposals = append(proposals, p)
	}
	if len(proposals) != 2 {
		t.Fatal(proposals)
	}
	first, second := proposals[0], proposals[1]
	accept := func(p project.Proposal, recheck *project.Proposal) (project.Decision, error) {
		return project.DecideReviewed(r, p, recheck, "accept", reconstruction.ApplyBatch)
	}
	if d, err := accept(first, nil); err != nil || d.Status != "accepted" {
		t.Fatal(d, err)
	}
	if _, err := accept(second, nil); !errors.Is(err, project.ErrReverify) {
		t.Fatal(err)
	}
	fresh, err := reconstruction.Reverify(context.Background(), r, second)
	if err != nil {
		t.Fatal(err)
	}
	if d, err := accept(second, &fresh); err != nil || d.Status != "accepted" || d.ID != second.ID {
		t.Fatal(d, err)
	}
	evidence, err := reconstruction.ReadEvidence(r, s.Project.ID)
	if err != nil {
		t.Fatal(err)
	}
	events := evidence[second.Changes[0].Node]
	if len(events) != 1 || events[0].CommitID != second.ID || events[0].Verified != fresh.Batch || fresh.Batch == second.Batch {
		t.Fatal(events)
	}
}
