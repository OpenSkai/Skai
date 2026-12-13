package applied

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"

	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	conversion "skyra/typesys-prototype/experiment/93-conversion"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestAppliedEvidence(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	write := func(name, text string) {
		t.Helper()
		if err := root.WriteFile(name, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	git := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
		cmd.Dir = root.Name()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatal(string(out), err)
		}
	}
	git("init", "-b", "main")
	write("go.mod", "module demo\ngo 1.25\n")
	const src = "package demo\n// Size counts bytes.\nfunc Size(s string) int {return len(s)}\n"
	write("size.go", src)
	git("add", ".")
	git("commit", "-m", "base")
	write("size.go", src+"\n")
	s, err := project.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(root, s)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for k, n := range s.Project.Nodes {
		if n.Name == "Size" {
			id = k
		}
	}
	q := reconstruction.Request{TreeID: s.Project.ID, Branch: s.Branch, Head: s.Head, Node: id, Revision: s.Project.Nodes[id].Revision, Candidate: "func Size(s string) int {return len([]byte(s))}"}
	report, err := reconstruction.Run(context.Background(), root, "verify", q, nil)
	if err != nil || report.Verified == "" {
		t.Fatal("dirty tree", report, err)
	}
	d := project.Draft{TreeID: q.TreeID, Branch: q.Branch, Head: q.Head, TreeRevision: s.Project.Revision, Message: "Reconstruct Size", Changes: []project.Change{{Node: id, Revision: q.Revision, Goal: report.Candidate, Source: &project.ImplementationReview{Ref: "$5"}}}}
	p, err := reconstruction.VerifyBatch(context.Background(), root, &s, d)
	if err != nil {
		t.Fatal(err)
	}
	decide := func() project.Decision {
		t.Helper()
		decision, err := project.DecideWithSource(root, p, "accept", reconstruction.ApplyBatch)
		if err != nil || decision.Status != "accepted" {
			t.Fatal(decision, err)
		}
		return decision
	}
	decision := decide()
	if decision != decide() {
		t.Fatal("repeated acceptance changed decision")
	}
	query := func(args ...string) string {
		t.Helper()
		var e conversion.Effects
		e.Node = node.Node{Directory: root.Name(), Executables: []string{"cat", "ls"}}
		e.Human = capabilities.All()
		e.Versioned = true
		reply := e.Exec(node.Exec{Argv: append([]string{"conversion"}, args...)})
		if reply.Exit != 0 {
			t.Fatal(reply.Stderr)
		}
		return reply.Stdout
	}
	check := func(applied, matched int) {
		t.Helper()
		var status struct {
			Summary struct{ Applied, Matched int }
		}
		if err := json.Unmarshal([]byte(query("status", ".")), &status); err != nil || status.Summary.Applied != applied || status.Summary.Matched != matched {
			t.Fatal(status, err)
		}
	}
	check(1, 1)
	var history struct {
		Records []struct {
			reconstruction.Evidence
			Current bool
		}
	}
	if err := json.Unmarshal([]byte(query("verifications", ".", id)), &history); err != nil || len(history.Records) != 2 {
		t.Fatal(history, err)
	}
	applied, old := history.Records[0], history.Records[1]
	if applied.Time.IsZero() || !applied.Current || old.Current || applied.CommitID != p.ID || applied.PreviousRevision != old.Revision || applied.Verified != p.Batch || applied.Candidate != report.CandidateSHA || applied.TreeRevision != decision.After || !applied.Samples.Strong() {
		t.Fatal(history)
	}
	// Reproduce a 101 manifest without the new structured fields.
	next, err := project.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	p.Changes[0].Source.Compared = 0
	oldProposal := project.NewImplementationProposal(p.Draft)
	decision.ID = oldProposal.ID
	next.Project.Commits = map[string]project.Commit{oldProposal.ID: {Proposal: oldProposal, Decision: decision}}
	raw, err := json.Marshal(next.Project)
	if err != nil {
		t.Fatal(err)
	}
	write(project.Manifest, string(raw))
	check(1, 1)
	if !strings.Contains(query("verifications", ".", id), oldProposal.ID) {
		t.Fatal("lost original commit ID")
	}
	write("size.go", strings.Replace(src, "return len(s)", "return 1", 1))
	check(0, 0)
	write("size.go", "package demo\n// Size counts bytes.\n"+report.Candidate+"\n")
	check(1, 1)
	git("add", "size.go")
	git("commit", "-m", "advance checkout")
	check(1, 0)
	if !strings.Contains(query("verifications", ".", id), "Git HEAD changed") {
		t.Fatal("missing reason")
	}
}
