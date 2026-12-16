package project

import (
	"fmt"
	"os"
	"slices"
)

// ReviewDecisions derives obsolete reviews from accepted commits without
// changing old proposals or recording a rejection on behalf of the human.
func ReviewDecisions(root *os.Root, proposals map[string]*Proposal) (map[string]Decision, error) {
	ids := make([]string, 0, len(proposals))
	for id := range proposals {
		ids = append(ids, id)
	}
	return decisions(root, ids, proposals)
}

func supersedingCommit(p *Proposal, commits map[string]Commit) string {
	if p == nil || p.Batch == "" || len(p.Changes) == 0 || !p.Valid() {
		return ""
	}
	var best string
	for id, c := range commits {
		q := c.Proposal
		if id == p.ID || id != q.ID || c.Decision.ID != id || c.Decision.Status != "accepted" || q.Batch == "" || p.TreeID != q.TreeID || p.Branch != q.Branch || p.Branch == "" && p.Head != q.Head || !q.Valid() {
			continue
		}
		covered := true
		for _, old := range p.Changes {
			if old.Source == nil || !slices.ContainsFunc(q.Changes, func(next Change) bool {
				return next.Source.Ready() && old.Node == next.Node && old.Revision == next.Revision && old.ProposedID == next.ProposedID && old.Goal == next.Goal && old.Source.Intent == next.Source.Intent
			}) {
				covered = false
				break
			}
		}
		if covered && (best == "" || c.AcceptedAt.After(commits[best].AcceptedAt) || c.AcceptedAt.Equal(commits[best].AcceptedAt) && id < best) {
			best = id
		}
	}
	return best
}

func superseded(p *Proposal, id string) Decision {
	return Decision{ID: p.ID, Status: "superseded", Count: len(p.Changes), SupersededBy: id, Reason: fmt.Sprintf("Commit %.12s applied the same code and intent. This review is archived.", id)}
}
