package reconstruction

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	"slices"
	"strings"
	"testing"
)

func TestBatch(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	write := func(path, text string) {
		t.Helper()
		if err := r.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	read := func(path string) string {
		t.Helper()
		raw, err := r.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	write("go.mod", "module demo\ngo 1.25\n")
	const a = "package demo\n// A counts bytes.\nfunc A(s string) int{return len(s)}\n// B counts bytes.\nfunc B(s string) int{return len(s)}\n"
	const c = "package demo\n// C counts bytes.\nfunc C(s string) int{return len(s)}\n"
	write("a.go", a)
	write("c.go", c)
	write("t_test.go", `package demo
import "testing"
func TestTogether(t *testing.T){
 if A("unseen")==0 && C("unseen")==0 { t.Fatal("only together") }
}`)
	s, err := project.Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(r, s)
	if err != nil {
		t.Fatal(err)
	}
	makeProposal := func(names string, body string) project.Proposal {
		t.Helper()
		d := project.Draft{TreeID: s.Project.ID, TreeRevision: s.Project.Revision, Message: "Lengths"}
		for _, name := range strings.Split(names, "") {
			for id, n := range s.Project.Nodes {
				if n.Name != name {
					continue
				}
				raw := "func " + name + "(s string) int {" + body + "}"
				target, err := resolveSnapshot(r, &s, Request{TreeID: s.Project.ID, Node: id, Revision: n.Revision})
				if err != nil {
					t.Fatal(err)
				}
				goal, err := target.validate(raw)
				if err != nil {
					t.Fatal(err)
				}
				d.Changes = append(d.Changes, project.Change{Node: id, Revision: n.Revision, Goal: goal, Source: &project.ImplementationReview{Ref: "$7"}})
			}
		}
		p, err := VerifyBatch(context.Background(), r, &s, d)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	decide := func(p project.Proposal, want string) {
		t.Helper()
		d, err := project.DecideWithSource(r, p, "accept", ApplyBatch)
		if err != nil || d.Status != want {
			t.Fatal(d, err)
		}
	}
	bad := makeProposal("AC", `if s=="unseen"{return 0}; return len(s)`)
	for _, change := range bad.Changes {
		if change.Source.Status != "failed" || !strings.Contains(change.Source.Details, "only together") {
			t.Fatal(change.Source)
		}
	}
	decide(bad, "conflict")
	mixed := makeProposal("B", "return 0")
	if mixed.Changes[0].Source.Status != "divergent" {
		t.Fatal(mixed)
	}
	decide(mixed, "conflict")
	stale := makeProposal("A", "return len([]byte(s))")
	write("extra.go", "package demo\n")
	if _, err := project.DecideWithSource(r, stale, "accept", ApplyBatch); !errors.Is(err, project.ErrReverify) {
		t.Fatal(err)
	}
	fresh, err := Reverify(context.Background(), r, stale)
	if err != nil || fresh.Batch == stale.Batch || !stale.SameEdits(fresh) {
		t.Fatal(err, fresh)
	}
	if _, err := project.DecideReviewed(r, stale, &bad, "accept", ApplyBatch); err == nil {
		t.Fatal("accepted different edits")
	}
	if err := r.Remove("extra.go"); err != nil {
		t.Fatal(err)
	}
	p := makeProposal("ABC", "return len([]byte(s))")
	if read("a.go") != a || read("c.go") != c {
		t.Fatal("source changed before acceptance")
	}
	decide(p, "accepted")
	decide(p, "accepted")
	if strings.Count(read("a.go"), "[]byte(s)") != 2 || !strings.Contains(read("c.go"), "[]byte(s)") {
		t.Fatal("incomplete changes")
	}
	next, err := project.Scan(r)
	if err != nil || next.Project.Commits[p.ID].Decision.After != next.Project.Revision || next.Project.Revision == s.Project.Revision {
		t.Fatal(err, "missing tree revision")
	}
}

func TestRollbackOnConcurrentEdit(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	edits := map[string]*fileEdit{}
	for _, path := range []string{"a", "b"} {
		if err := r.WriteFile(path, []byte(path), 0600); err != nil {
			t.Fatal(err)
		}
		edits[path] = &fileEdit{before: []byte("a"), after: []byte("new"), mode: 0600}
	}
	if _, err := replaceFiles(r, []string{"a", "b"}, edits); err == nil {
		t.Fatal("overwrote concurrent edit")
	}
	for path := range edits {
		data, err := r.ReadFile(path)
		if err != nil || string(data) != path {
			t.Fatal(path, err, string(data))
		}
	}
}

func TestProbeAndVariationShape(t *testing.T) {
	values := probes("", `compare case-insensitively with "intent-only" and file.go`)
	if slices.Contains(values, "case-insensitively") || !slices.Contains(values, "intent-only") || !slices.Contains(values, "file.go") {
		t.Fatal(values)
	}
	raw, _ := json.Marshal(SamplePlan())
	if !strings.Contains(string(raw), `"original_varied":null`) {
		t.Fatal(string(raw))
	}
}
