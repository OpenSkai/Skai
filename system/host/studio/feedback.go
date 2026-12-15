package studio

import (
	"os"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	"slices"
	"strings"
)

// Track only this conversation's published proposals. Replay never consults
// the current project to reconstruct past model calls.
type reviews map[string]*project.Proposal

func (p reviews) read(dir string) map[string]project.Decision {
	if len(p) == 0 {
		return nil
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil
	}
	defer root.Close()
	// If the workspace is temporarily unavailable retry at the next boundary.
	decisions, _ := project.ReviewDecisions(root, p)
	return decisions
}

func (p reviews) updates(dir string) []project.Decision {
	var updates []project.Decision
	for id, d := range p.read(dir) {
		delete(p, id)
		updates = append(updates, d)
	}
	slices.SortFunc(updates, func(a, b project.Decision) int { return strings.Compare(a.ID, b.ID) })
	return updates
}
