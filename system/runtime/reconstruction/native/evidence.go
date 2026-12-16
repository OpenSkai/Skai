package reconstruction

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"skyra/system/runtime/steps"
	"sort"
	"strings"
	"time"

	project "skyra/system/runtime/project"
)

const evidenceDir = ".skyra/conversion"

// Evidence contains no generated source, test output, or model transcript.
// A verification is about a particular input node and candidate, not every
// implementation of the intent.
type Evidence struct {
	CommitID         string          `json:"commit_id,omitempty"`
	PreviousRevision string          `json:"previous_revision,omitempty"`
	TreeRevision     string          `json:"tree_revision,omitempty"`
	Review           *Review         `json:"review,omitempty"`
	Samples          *Samples        `json:"samples,omitempty"`
	Counterexample   *Counterexample `json:"counterexample,omitempty"`
	Time             time.Time       `json:"time,omitzero"`
	Tree             string          `json:"tree_id"`
	Branch           string          `json:"branch"`
	Head             string          `json:"head"`
	Node             string          `json:"node_id"`
	Revision         string          `json:"revision"`
	Candidate        string          `json:"candidate_sha256"`
	Action           string          `json:"action"`
	Outcome          string          `json:"outcome"`
	Verified         string          `json:"verified_inputs,omitempty"`
	Version          string          `json:"version,omitempty"`
}

func (s *Samples) Strong() bool {
	return s != nil && s.Varied != nil && *s.Varied && s.Total > 0 && s.Total == s.Compared && s.Mismatches == 0
}

func (p Report) VerificationOutcome() string {
	if p.Verified != "" {
		return "matched"
	}
	if p.Counterexample != nil {
		return "divergent"
	}
	if p.Samples != nil && p.Samples.Varied != nil && !*p.Samples.Varied && len(p.Checks) == 3 && p.Checks[1].Passed {
		return "inconclusive"
	}
	return "failed"
}
func record(ctx context.Context, root *os.Root, op string, q Request, p Report) error {
	e := Evidence{Review: &p.Review, Samples: p.Samples, Counterexample: p.Counterexample, Time: steps.Timestamp(ctx), Tree: q.TreeID, Branch: q.Branch, Head: q.Head, Node: q.Node, Revision: q.Revision, Candidate: digest([]byte(p.Candidate)), Action: op, Outcome: "generated", Verified: p.Verified, Version: p.Version}
	switch op {
	case "verify":
		e.Outcome = p.VerificationOutcome()
	case "build":
		e.Outcome = "built"
	case "apply":
		e.Outcome = "applied"
		s, err := project.Scan(root)
		if err != nil {
			return err
		}
		n := s.Project.Nodes[q.Node]
		if s.Project.ID != q.TreeID || s.Branch != q.Branch || s.Head != q.Head || s.Project.Implementations[n.Implementation].Digest != e.Candidate {
			return fmt.Errorf("workspace changed during application")
		}
		e.PreviousRevision, e.Revision, e.TreeRevision = q.Revision, n.Revision, s.Project.Revision
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	dest := filepath.Join(evidenceDir, digest(data)+".json")
	return steps.Publish(ctx, "record", "", dest, data, func() error {
		if err = root.MkdirAll(evidenceDir, 0700); err != nil {
			return err
		}
		tmp := filepath.Join(evidenceDir, ".pending-"+rand.Text())
		if err = root.WriteFile(tmp, data, 0600); err != nil {
			return err
		}
		defer root.Remove(tmp)
		return root.Rename(tmp, dest)
	})
}

// ReadEvidence never creates storage. Incomplete or corrupt records must
// not silently turn into a claim that a project has no prior checks.
func ReadEvidence(root *os.Root, tree string) (map[string][]Evidence, error) {
	byNode := map[string][]Evidence{}
	commits, err := project.AcceptedImplementations(root, tree)
	if err != nil {
		return nil, err
	}
	for _, commit := range commits {
		p := commit.Proposal
		if commit.Recheck != nil {
			p = *commit.Recheck
		}
		for _, change := range p.Changes {
			review := change.Source
			revision := commit.Applied[change.Node]
			if revision == "" || review == nil || !review.Ready() || digest([]byte(change.Goal)) != change.ProposedID {
				continue
			}
			count := review.Compared
			if count == 0 && commit.AcceptedAt.IsZero() {
				// 101 stored counts in the signed-off review text. Never infer
				// coverage from a standalone verification of a similar candidate.
				var total int
				if _, err := fmt.Sscanf(review.Details, "%d of %d inputs compared · 0 differences", &count, &total); err != nil || count != total {
					continue
				}
			}
			if count <= 0 {
				continue
			}
			// The batch gate issues matched only for complete, varied comparisons.
			varied := true
			samples := &Samples{ChallengeSHA: review.ChallengeSHA, Total: count, Compared: count, Varied: &varied, Generator: "Combined implementation verification"}
			samples.Mismatches = review.Differences
			ev := Evidence{Action: "apply", Outcome: "applied", CommitID: commit.Proposal.ID, Time: commit.AcceptedAt, Tree: tree, TreeRevision: commit.Decision.After, Node: change.Node, Branch: p.Branch, Head: p.Head, PreviousRevision: change.Revision, Revision: revision, Candidate: change.ProposedID, Verified: p.Batch, Samples: samples}
			byNode[change.Node] = append(byNode[change.Node], ev)
		}
	}
	dir, err := root.OpenRoot(evidenceDir)
	if os.IsNotExist(err) {
		sortEvidence(byNode)
		return byNode, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	entries, err := fs.ReadDir(dir.FS(), ".")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		if !entry.Type().IsRegular() {
			return nil, fmt.Errorf("invalid evidence file %s", entry.Name())
		}
		data, err := dir.ReadFile(entry.Name())
		if err != nil {
			return nil, err
		}
		var e Evidence
		if entry.Name() != digest(data)+".json" || json.Unmarshal(data, &e) != nil || e.Node == "" || e.Revision == "" {
			return nil, fmt.Errorf("invalid conversion record %s", entry.Name())
		}
		if e.Tree == tree {
			byNode[e.Node] = append(byNode[e.Node], e)
		}
	}
	sortEvidence(byNode)
	return byNode, nil
}

func sortEvidence(byNode map[string][]Evidence) {
	for _, list := range byNode {
		sort.SliceStable(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if a.Time.IsZero() != b.Time.IsZero() {
				return a.Time.IsZero()
			}
			if a.Time.Equal(b.Time) {
				return a.CommitID < b.CommitID
			}
			return a.Time.After(b.Time)
		})
	}
}
