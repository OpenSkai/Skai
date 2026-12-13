package project

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
)

type Change struct {
	Node       string   `json:"node"`
	Revision   string   `json:"revision"`
	Goal       string   `json:"goal"`
	Name       string   `json:"name"`
	Parents    []string `json:"parents"`
	Previous   string   `json:"previous"`
	PreviousID string   `json:"previousID"`
	ProposedID string   `json:"proposedID"`
}
type Draft struct {
	TreeID       string   `json:"treeID"`
	TreeRevision string   `json:"treeRevision"`
	Branch       string   `json:"branch"`
	Head         string   `json:"head"`
	Message      string   `json:"message"`
	Changes      []Change `json:"changes"`
}
type Proposal struct {
	Draft
	Nonce string `json:"nonce"`
	ID    string `json:"id"`
}
type Decision struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Count  int    `json:"count"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Reason string `json:"reason,omitempty"`
}
type Commit struct {
	Proposal Proposal `json:"proposal"`
	Decision Decision `json:"decision"`
}

func (p Proposal) digest() string { p.ID = ""; return contentID(p) }
func NewProposal(s *Snapshot, d Draft) (Proposal, error) {
	p := Proposal{Draft: d, Nonce: rand.Text()}
	if s.Historical || s.Base == "" || s.Project.ID != d.TreeID || d.Branch != s.Branch || (s.Branch == "" && d.Head != s.Head) {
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
		if seen[c.Node] || strings.TrimSpace(c.Goal) == "" || c.Goal == s.Project.Intents[n.Intent] {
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
	d := Decision{ID: p.ID, Count: len(p.Changes)}
	if p.digest() != p.ID || (action != "accept" && action != "reject") {
		return d, errors.New("invalid proposal or action")
	}
	_, err := withLock(r, func() (Snapshot, error) {
		var empty Snapshot
		prior, err := Decisions(r, []string{p.ID})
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
				return saveLocked(r, s, &Commit{p, d})
			}
			d.Status = "conflict"
			d.Reason = conflict.Error()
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
