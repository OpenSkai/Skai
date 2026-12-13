package project

import (
	"bytes"
	"os"
	"testing"
)

func TestTreeCommit(t *testing.T) {
	for _, mode := range []string{"accept", "reject", "conflict", "tamper"} {
		t.Run(mode, func(t *testing.T) {
			r, err := os.OpenRoot(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			s, err := Scan(r)
			if err != nil {
				t.Fatal(err)
			}
			a := s.Project.Add(s.Project.Root, "A")
			b := s.Project.Add(s.Project.Root, "B")
			c := s.Project.Add(s.Project.Root, "C")
			if err = s.Project.SetIntent(a, "original"); err != nil {
				t.Fatal(err)
			}
			s, err = Save(r, s)
			if err != nil {
				t.Fatal(err)
			}
			p, err := NewProposal(&s, Draft{TreeID: s.Project.ID, TreeRevision: s.Project.Revision, Message: "Update", Changes: []Change{
				{Node: a, Revision: s.Project.Nodes[a].Revision, Goal: "new A"},
				{Node: b, Revision: s.Project.Nodes[b].Revision, Goal: "new B"},
			}})
			if err != nil {
				t.Fatal(err)
			}
			if p.Changes[0].Previous != "original" {
				t.Fatal(p)
			}
			change := c
			if mode == "conflict" {
				change = b
			}
			if err = s.Project.SetIntent(change, "human"); err != nil {
				t.Fatal(err)
			}
			s, err = Save(r, s)
			if err != nil {
				t.Fatal(err)
			}
			before, _ := r.ReadFile(Manifest)
			op := "accept"
			if mode == "reject" {
				op = "reject"
			}
			if mode == "tamper" {
				p.Changes[1].Goal = "forged"
			}
			d, err := Decide(r, p, op)
			after, _ := r.ReadFile(Manifest)
			if mode != "accept" && !bytes.Equal(before, after) {
				t.Fatal("unexpected change")
			}
			if mode == "tamper" {
				if err == nil {
					t.Fatal("accepted tampered diff")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if d.Status != map[string]string{"accept": "accepted", "reject": "rejected", "conflict": "conflict"}[mode] {
				t.Fatal(d)
			}
			if again, err := Decide(r, p, "accept"); err != nil || again != d {
				t.Fatal(again, err)
			}
			if mode != "accept" {
				return
			}
			next, err := Scan(r)
			if err != nil {
				t.Fatal(err)
			}
			tree := next.Project
			if d.Before != s.Project.Revision || d.After != tree.Revision || d.After == d.Before || tree.Intents[p.Changes[0].PreviousID] != "original" {
				t.Fatal(d)
			}
			for id, want := range map[string]string{a: "new A", b: "new B", c: "human"} {
				if tree.Intents[tree.Nodes[id].Intent] != want {
					t.Fatal(id, want)
				}
			}
			next.Project.Commits = nil
			next, err = Save(r, next)
			if err != nil || next.Project.Commits[p.ID].Decision != d {
				t.Fatal(err, next.Project.Commits)
			}
		})
	}
}
