package project

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"
)

type ImplementationReview struct {
	Plan         *RevisionPlan `json:"plan,omitempty"`
	Differences  int           `json:"differences,omitempty"`
	Unexplained  int           `json:"unexplained,omitempty"`
	ChallengeSHA string        `json:"challenge_sha256,omitempty"`
	Compared     int           `json:"compared,omitempty"`
	Ref          string        `json:"ref"`
	Status       string        `json:"status"`
	Intent       string        `json:"intent"`
	Details      string        `json:"details"`
}
type Change struct {
	Source     *ImplementationReview `json:"source,omitempty"`
	Node       string                `json:"node"`
	Revision   string                `json:"revision"`
	Goal       string                `json:"goal"`
	Name       string                `json:"name"`
	Parents    []string              `json:"parents"`
	Previous   string                `json:"previous"`
	PreviousID string                `json:"previousID"`
	ProposedID string                `json:"proposedID"`
}
type Draft struct {
	Records      []DecisionRecord `json:"decisions,omitempty"`
	Batch        string           `json:"batch,omitempty"`
	TreeID       string           `json:"treeID"`
	TreeRevision string           `json:"treeRevision"`
	Branch       string           `json:"branch"`
	Head         string           `json:"head"`
	Message      string           `json:"message"`
	Changes      []Change         `json:"changes"`
}
type Proposal struct {
	Draft
	Nonce string `json:"nonce"`
	ID    string `json:"id"`
}
type Decision struct {
	SupersededBy string `json:"superseded_by,omitempty"`
	ID           string `json:"id"`
	Status       string `json:"status"`
	Count        int    `json:"count"`
	Before       string `json:"before,omitempty"`
	After        string `json:"after,omitempty"`
	Reason       string `json:"reason,omitempty"`
}
type Commit struct {
	Recheck    *Proposal         `json:"recheck,omitempty"`
	AcceptedAt time.Time         `json:"acceptedAt,omitzero"`
	Applied    map[string]string `json:"applied,omitempty"`
	Proposal   Proposal          `json:"proposal"`
	Decision   Decision          `json:"decision"`
}

func (p Proposal) digest() string { p.ID = ""; return contentID(p) }

// NewImplementationProposal binds the reviewed source and combined test results.
func NewImplementationProposal(d Draft) Proposal {
	p := Proposal{Draft: d, Nonce: rand.Text()}
	p.ID = p.digest()
	return p
}
func NewProposal(s *Snapshot, d Draft) (Proposal, error) {
	p := Proposal{Draft: d, Nonce: rand.Text()}
	if err := d.ValidateRecords(); err != nil {
		return p, err
	}
	if d.Batch != "" || s.Historical || s.Base == "" || s.Project.ID != d.TreeID || d.Branch != s.Branch || (s.Branch == "" && d.Head != s.Head) {
		return p, errors.New("project or branch changed, review the working tree again")
	}
	if d.TreeRevision == "" || strings.TrimSpace(d.Message) == "" || len(d.Changes) == 0 {
		return p, errors.New("expected a message and changes from a versioned tree")
	}
	seen := map[string]bool{}
	p.Changes = make([]Change, len(d.Changes))
	for i, c := range d.Changes {
		n, ok := s.Project.Nodes[c.Node]
		if !ok || c.Revision == "" || n.Revision != c.Revision {
			return p, fmt.Errorf("node %s changed since review, refresh the tree", c.Node)
		}
		if c.Source != nil || seen[c.Node] || strings.TrimSpace(c.Goal) == "" || c.Goal == s.Project.Intents[n.Intent] {
			return p, fmt.Errorf("expected one new nonempty intent for %s", n.Name)
		}
		seen[c.Node] = true
		parents := []string{}
		for id := n.Parent; id != ""; id = s.Project.Nodes[id].Parent {
			parents = append(parents, s.Project.Nodes[id].Name)
		}
		slices.Reverse(parents)
		p.Changes[i] = Change{Node: c.Node, Revision: c.Revision, Goal: c.Goal, Name: n.Name, Parents: parents, Previous: s.Project.Intents[n.Intent], PreviousID: n.Intent, ProposedID: digest([]byte(c.Goal))}
	}
	p.ID = p.digest()
	return p, nil
}

// Decisions are read outside replay, only for proposals in this conversation.
func Decisions(r *os.Root, ids []string) (map[string]Decision, error) {
	return decisions(r, ids, nil)
}
func decisions(r *os.Root, ids []string, proposals map[string]*Proposal) (map[string]Decision, error) {
	out := map[string]Decision{}
	b, err := load(r)
	if err != nil {
		return nil, err
	}
	var saved struct{ Commits map[string]Commit }
	if b != nil {
		if err = json.Unmarshal(b, &saved); err != nil {
			return nil, err
		}
	}
	for _, id := range ids {
		if len(id) != 64 || strings.Trim(id, "0123456789abcdef") != "" {
			return nil, errors.New("invalid proposal ID")
		}
		if c, ok := saved.Commits[id]; ok {
			out[id] = c.Decision
			continue
		}
		raw, err := r.ReadFile(".skyra/review-" + id)
		if os.IsNotExist(err) {
			if p := proposals[id]; p != nil && p.ID == id {
				if other := supersedingCommit(p, saved.Commits); other != "" {
					out[id] = superseded(p, other)
				}
			}
			continue
		}
		if err != nil {
			return nil, err
		}
		var d Decision
		if err = json.Unmarshal(raw, &d); err != nil {
			return nil, err
		}
		if d.ID != id || (d.Status != "rejected" && d.Status != "conflict") {
			return nil, errors.New("invalid decision")
		}
		out[id] = d
	}
	return out, nil
}

func Decide(r *os.Root, p Proposal, action string) (Decision, error) {
	return DecideWithSource(r, p, action, nil)
}

// ApplySource runs under the project lock. Undo is needed only until the
// refreshed import and acceptance have been saved in the same manifest.
type ApplySource func(*os.Root, Snapshot, Proposal) (undo func() error, err error)

func DecideWithSource(r *os.Root, p Proposal, action string, apply ApplySource) (Decision, error) {
	return DecideReviewed(r, p, nil, action, apply)
}

// A changed module can be checked again without changing the human's
// proposal ID. A different edit or intent always requires another proposal.
var ErrReverify = errors.New("Module inputs changed. Reverify this batch before accepting it.")

func (p Proposal) Valid() bool { return p.ID == p.digest() }

func (p Proposal) SameEdits(q Proposal) bool {
	if contentID(p.Records) != contentID(q.Records) || !q.Valid() || p.Batch == "" || q.Batch == "" || p.TreeID != q.TreeID || p.Branch != q.Branch || p.Head != q.Head || p.Message != q.Message || len(p.Changes) != len(q.Changes) {
		return false
	}
	for i, c := range p.Changes {
		v := q.Changes[i]
		if c.Source == nil || v.Source == nil || c.Node != v.Node || c.Revision != v.Revision || c.Goal != v.Goal || c.Previous != v.Previous || c.ProposedID != v.ProposedID || c.Source.Intent != v.Source.Intent || contentID(c.Source.Plan) != contentID(v.Source.Plan) {
			return false
		}
	}
	return true
}

func DecideReviewed(r *os.Root, p Proposal, recheck *Proposal, action string, apply ApplySource) (Decision, error) {
	d := Decision{ID: p.ID, Count: len(p.Changes)}
	checked := p
	if recheck != nil {
		if !p.SameEdits(*recheck) {
			return d, errors.New("the recheck changed the proposal")
		}
		checked = *recheck
	}
	if p.digest() != p.ID || (action != "accept" && action != "reject") {
		return d, errors.New("invalid proposal or action")
	}
	_, err := withLock(r, func() (Snapshot, error) {
		var empty Snapshot
		prior, err := ReviewDecisions(r, map[string]*Proposal{p.ID: &p})
		if err != nil {
			return empty, err
		}
		if old, ok := prior[p.ID]; ok {
			d = old
			return empty, nil
		}
		if action == "accept" {
			s, err := Scan(r)
			if err != nil {
				return empty, err
			}
			if p.Batch != "" {
				if apply == nil {
					return s, errors.New("implementation review unavailable")
				}
				d.Before = s.Project.Revision
				undo, conflict := apply(r, s, checked)
				if errors.Is(conflict, ErrReverify) {
					return s, conflict
				}
				if conflict == nil {
					next, err := Scan(r)
					if err == nil && (next.Base != s.Base || next.Head != s.Head || next.Branch != s.Branch) {
						err = errors.New("workspace changed while applying")
					}
					if err == nil {
						for _, change := range p.Changes {
							n := next.Project.Nodes[change.Node]
							if next.Project.Implementations[n.Implementation].Digest != change.ProposedID {
								err = fmt.Errorf("%s changed while applying the commit", change.Name)
								break
							}
						}
					}
					if err == nil {
						for _, change := range p.Changes {
							if plan := change.Source.Plan; plan != nil && plan.Intent != plan.Previous {
								if err = next.Project.SetIntent(change.Node, plan.Intent); err != nil {
									return s, errors.Join(err, undo())
								}
								n := next.Project.Nodes[change.Node]
								n.IntentSource = "think"
								next.Project.Nodes[change.Node] = n
							}
						}
						next.Project.revise()
						d.After = next.Project.Revision
						d.Status = "accepted"
						commit := Commit{Proposal: p, Recheck: recheck, Decision: d, AcceptedAt: time.Now().UTC(), Applied: map[string]string{}}
						for _, change := range p.Changes {
							commit.Applied[change.Node] = next.Project.Nodes[change.Node].Revision
						}
						next, err = saveLocked(r, next, &commit)
					}
					if err != nil {
						return s, errors.Join(err, undo())
					}
					return next, nil
				}
				d.Status = "conflict"
				d.Reason = conflict.Error()
			} else {
				fresh, conflict := NewProposal(&s, p.Draft)
				if conflict == nil {
					d.Before = s.Project.Revision
					for i, c := range fresh.Changes {
						if c.PreviousID != p.Changes[i].PreviousID || c.Previous != p.Changes[i].Previous || c.ProposedID != p.Changes[i].ProposedID {
							return s, errors.New("invalid proposed diff")
						}
						if err = s.Project.SetIntent(c.Node, c.Goal); err != nil {
							return s, err
						}
						n := s.Project.Nodes[c.Node]
						n.IntentSource = "think"
						s.Project.Nodes[c.Node] = n
					}
					s.Project.revise()
					d.Status = "accepted"
					d.After = s.Project.Revision
					return saveLocked(r, s, &Commit{Proposal: p, Decision: d, AcceptedAt: time.Now().UTC()})
				}
				d.Status = "conflict"
				d.Reason = conflict.Error()
			}
		} else {
			d.Status = "rejected"
		}
		// Rejections and conflicts never touch the project manifest.
		raw, err := json.Marshal(d)
		if err != nil {
			return empty, err
		}
		tmp := ".skyra/" + rand.Text()
		if err = r.WriteFile(tmp, raw, 0600); err != nil {
			return empty, err
		}
		defer r.Remove(tmp)
		return empty, r.Rename(tmp, ".skyra/review-"+p.ID)
	})
	return d, err
}

// AcceptedImplementations reads the same durable record as Decisions. There
// is no second evidence write that can fail after the commit is visible.
func AcceptedImplementations(r *os.Root, tree string) ([]Commit, error) {
	raw, err := load(r)
	if err != nil || raw == nil {
		return nil, err
	}
	p, err := decode(raw)
	if err != nil || p.ID != tree {
		return nil, err
	}
	var out []Commit
	for id, c := range p.Commits {
		if c.Proposal.Batch == "" || c.Decision.Status != "accepted" {
			continue
		}
		if c.Proposal.TreeID != tree || id != c.Decision.ID || c.Proposal.ID != id || c.Proposal.digest() != id {
			return nil, errors.New("invalid implementation commit")
		}
		if c.Recheck != nil && !c.Proposal.SameEdits(*c.Recheck) {
			return nil, errors.New("invalid batch recheck")
		}
		out = append(out, c)
	}
	return out, nil
}
