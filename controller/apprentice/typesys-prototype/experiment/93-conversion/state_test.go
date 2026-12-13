package conversion

import (
	"testing"

	project "skyra/typesys-prototype/experiment/86-living-tree"
	selective "skyra/typesys-prototype/experiment/88-selective-context"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
)

func TestIndependentState(t *testing.T) {
	p := project.New("demo")
	p.Nodes["node"] = project.Node{Implementation: "code"}
	p.Implementations["code"] = project.Implementation{Digest: "installed"}
	s := project.Snapshot{Branch: "main", Project: p}
	row := selective.Row{ID: "node"}
	varied := true
	applied := record{Reason: "suite changed", Evidence: reconstruction.Evidence{Branch: "main", CommitID: "accepted", Outcome: "applied", Candidate: "installed", Samples: &reconstruction.Samples{Varied: &varied, Compared: 10, Total: 10, Mismatches: 2}}}
	matched := record{Current: true, Evidence: reconstruction.Evidence{Branch: "main", Outcome: "matched", Candidate: "other", Samples: &reconstruction.Samples{Varied: &varied, Compared: 12, Total: 12}}}
	state := installedState(&s, row, []record{applied})
	if !state.Applied || state.Verified || state.Compatibility != "intentional" || state.Reason != "suite changed" {
		t.Fatal(state)
	}
	state = installedState(&s, row, []record{matched, applied})
	if !state.Matched || state.Verified || !state.Applied {
		t.Fatal(state)
	}
	matched.Candidate = "installed"
	state = installedState(&s, row, []record{matched, applied})
	if !state.Verified || state.Compatibility != "intentional" || state.Reason != "" {
		t.Fatal(state)
	}
	s.Branch = "different"
	if installedState(&s, row, []record{applied}).Applied {
		t.Fatal("foreign branch")
	}
	s.Branch = "main"
	p.Implementations["code"] = project.Implementation{Digest: "installed", Missing: true}
	if installedState(&s, row, []record{applied}).Applied {
		t.Fatal("missing implementation")
	}
}
