package reconstruction

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"strings"

	project "skyra/typesys-prototype/experiment/86-living-tree"
)

// A preview changes only the contract visible to the isolated sessions.
// Keep the live revision as the optimistic lock on both source and intent.
func preview(s *project.Snapshot, id string, plan *project.RevisionPlan) (*project.Snapshot, error) {
	if plan == nil {
		return s, nil
	}
	n, ok := s.Project.Nodes[id]
	if !ok || plan.Previous != s.Project.Intents[n.Intent] || strings.TrimSpace(plan.Intent) == "" {
		return nil, errors.New("draft intent is stale or empty")
	}
	if plan.Previous == plan.Intent {
		return s, nil
	}
	next := *s
	next.Project.Nodes = maps.Clone(s.Project.Nodes)
	next.Project.Intents = maps.Clone(s.Project.Intents)
	if err := next.Project.SetIntent(id, plan.Intent); err != nil {
		return nil, err
	}
	n = next.Project.Nodes[id]
	n.IntentSource = "draft"
	next.Project.Nodes[id] = n
	return &next, nil
}

func revisionTarget(r *os.Root, s *project.Snapshot, q Request, plan *project.RevisionPlan) (target, error) {
	view, err := preview(s, q.Node, plan)
	if err != nil {
		return target{}, err
	}
	t, err := resolveSnapshot(r, view, q)
	if err != nil {
		return t, err
	}
	t.compatibility = plan != nil
	t.challenge, err = readChallenge(r, view, q.Node, plan != nil)
	if err != nil {
		return t, err
	}
	if view != s {
		old, err := ReadChallenge(r, s, q.Node)
		if err != nil {
			return t, err
		}
		t.priorInputs = append(probes("func"+string(t.data[t.params:t.end]), plan.Previous), old.Inputs...)
	}
	return t, nil
}

// Include full-value digests from the comparison, even for truncated displays.
func bindCases(q Request, intent string, report *Report) []Counterexample {
	out := []Counterexample{}
	if !report.complete || len(report.differences) != report.Samples.Mismatches {
		return out
	}
	for _, row := range report.differences {
		if row.Key == "" {
			return nil
		}
		data, _ := json.Marshal([]any{q.TreeID, q.Node, q.Revision, intent, digest([]byte(q.Candidate)), report.Samples.ChallengeSHA, row.Source, row.Index, row.Key})
		row.Key = digest(data)
		out = append(out, row)
	}
	return out
}

func classifyChanges(c *project.Change, p *Report, records []project.DecisionRecord) (string, error) {
	plan := c.Source.Plan
	if plan == nil {
		return "", nil
	}
	allowed := map[string]int{}
	for _, a := range plan.Allowed {
		if a.Decision < 1 || a.Decision > len(records) || allowed[a.Key] != 0 {
			return "", errors.New("invalid or duplicate compatibility decision")
		}
		if id := records[a.Decision-1].Node; id != "" && id != c.Node {
			return "", errors.New("decision belongs to another node")
		}
		allowed[a.Key] = a.Decision
	}
	s := p.Samples
	c.Source.Differences = s.Mismatches
	c.Source.Unexplained = s.Mismatches
	var detail strings.Builder
	for _, row := range p.differences {
		why := "unexplained"
		if i := allowed[row.Key]; i > 0 {
			delete(allowed, row.Key)
			c.Source.Unexplained--
			why = fmt.Sprintf("decision %d · %s", i, records[i-1].Question)
		}
		fmt.Fprintf(&detail, "%s #%d · %s → %s (was %s) · %s\n", row.Source, row.Index, row.Input, row.Candidate, row.Original, why)
	}
	if len(allowed) != 0 {
		return "", errors.New("stale compatibility case, verify and review the differences again")
	}
	if s.Mismatches > 0 && c.Source.Unexplained == 0 && p.complete && s.Compared == s.Total && s.Varied != nil && *s.Varied && len(p.Checks) == 3 && p.Checks[0].Passed && p.Checks[1].Passed && len(s.ChallengeResults) > 0 {
		c.Source.Status = "intentional"
	}
	return fmt.Sprintf("%d preserved · %d unexplained\n", s.Compared-s.Mismatches, c.Source.Unexplained) + detail.String(), nil
}

// DraftStep never records speculative verification as live conversion evidence.
func DraftStep(ctx context.Context, r *os.Root, s *project.Snapshot, q Request, plan project.RevisionPlan, op string, ask Ask) (map[string]any, error) {
	t, err := revisionTarget(r, s, q, &plan)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"type": "draft_result", "node": q.Node, "name": t.name, "revision": q.Revision, "intent": plan.Intent}
	switch op {
	case "challenge":
		view, err := preview(s, q.Node, &plan)
		if err != nil {
			return nil, err
		}
		suite, err := generateChallenge(ctx, r, view, q.Node, ask, true)
		if err != nil {
			return nil, err
		}
		out["cases"] = suite.Cases
		out["challenge_sha256"] = suite.Hash
	case "reconstruct":
		src, err := generate(ctx, t.contract, ask)
		if err != nil {
			return nil, err
		}
		candidate, err := t.validate(src)
		if err != nil {
			return nil, err
		}
		out["candidate"] = candidate
		out["candidate_sha256"] = digest([]byte(candidate))
	case "verify":
		if len(t.challenge.Cases) == 0 {
			return nil, errors.New("run draft.challenge(node) before verifying")
		}
		src, err := t.validate(q.Candidate)
		if err != nil || src != q.Candidate {
			return nil, errors.New("invalid draft candidate")
		}
		dir, err := os.MkdirTemp("", "skyra-preview-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		rel, hash, err := stage(r, t, q, dir)
		if err != nil {
			return nil, err
		}
		report := Report{Samples: SamplePlan(), Review: t.review}
		report.verify(ctx, t, dir, rel, hash, nil)
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out["status"] = report.VerificationOutcome()
		out["checks"] = report.Checks
		out["samples"] = report.Samples
		out["changed"] = bindCases(q, plan.Intent, &report)
		out["preserved"] = report.Samples.Compared - report.Samples.Mismatches
		out["candidate_sha256"] = digest([]byte(q.Candidate))
	default:
		return nil, errors.New("unknown draft operation")
	}
	return out, nil
}
