package conversion

import (
	project "skyra/typesys-prototype/experiment/86-living-tree"
	selective "skyra/typesys-prototype/experiment/88-selective-context"
)

// Installation follows the declaration digest. Verification also depends on
// the current contract, checkout and suite. Compatibility describes the
// accepted transition, even if a later comparison matches a new candidate.
type implementationState struct {
	Node          string `json:"node"`
	Name          string `json:"name"`
	Path          string `json:"path"`
	Applied       bool   `json:"applied"`
	Verified      bool   `json:"verified"`
	Matched       bool   `json:"matched"`
	Compatibility string `json:"compatibility"`
	Commit        string `json:"commit_id,omitempty"`
	Reason        string `json:"verification_reason,omitempty"`
}

func installedState(s *project.Snapshot, n selective.Row, records []record) implementationState {
	state := implementationState{Node: n.ID, Name: n.Name, Path: n.Path, Compatibility: "unknown"}
	slot := s.Project.Nodes[n.ID]
	impl := s.Project.Implementations[slot.Implementation]
	for _, ev := range records {
		same := !slot.Absent && !impl.Missing && impl.Digest != "" && ev.Candidate == impl.Digest
		if ev.Current && (ev.Outcome == "matched" || ev.Outcome == "built" || ev.Outcome == "applied") {
			if same {
				state.Verified = true
			}
			if ev.Samples.Strong() {
				state.Matched = true
			}
		}
		if !same || ev.Outcome != "applied" || ev.Branch != s.Branch || ev.Branch == "" && ev.Head != s.Head || state.Applied {
			continue
		}
		state.Applied = true
		state.Commit = ev.CommitID
		state.Reason = ev.Reason
		if ev.Samples.Strong() {
			state.Compatibility = "preserved"
		} else if ev.CommitID != "" && ev.Samples != nil && ev.Samples.Mismatches > 0 {
			state.Compatibility = "intentional"
		}
	}
	if state.Verified {
		state.Reason = ""
	} else if state.Applied && state.Matched {
		state.Reason = "current match covers a different candidate, installed source was the baseline"
	}
	return state
}
