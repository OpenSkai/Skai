package project

import (
	"os"
	"testing"
)

func TestRevisionBoundIntent(t *testing.T) {
	r := fixture(t)
	write(t, r, "main.go", "package demo\n// Read loads data.\nfunc Read(){}\nfunc Write(){}")
	first := save(t, r, scan(t, r))
	id, n := find(t, first.Project, "Read")
	other, _ := find(t, first.Project, "Write")
	initial := first.Project.Revision
	if len(n.Revision) != 64 || len(initial) != 64 || scan(t, r).Project.Revision != initial {
		t.Fatal("unstable revisions")
	}
	edit := IntentEdit{TreeID: first.Project.ID, Node: id, Revision: n.Revision, Goal: "Read the saved state.", Proposed: true}
	if err := first.Project.SetIntent(other, "Write the state."); err != nil {
		t.Fatal(err)
	}
	updated := save(t, r, first)
	if updated.Project.Revision == initial || updated.Project.Nodes[id].Revision != n.Revision {
		t.Fatal("unrelated intent affected target")
	}
	write(t, r, "new.go", "package demo\nfunc Added(){}")
	newer := scan(t, r)
	if newer.Project.Revision == updated.Project.Revision || scan(t, r).Project.Revision != newer.Project.Revision {
		t.Fatal("two scans disagree on new nodes")
	}
	accepted, err := ApplyIntent(r, edit)
	if err != nil {
		t.Fatal(err)
	}
	final := accepted.Project.Nodes[id]
	if final.IntentSource != "think" || final.Revision == n.Revision || accepted.Project.Intents[final.Intent] != edit.Goal || accepted.Project.Intents[n.Intent] != "Read loads data." || accepted.Project.Nodes[other].Intent != updated.Project.Nodes[other].Intent {
		t.Fatal("intent merge failed", final)
	}
	if _, err := ApplyIntent(r, edit); err == nil {
		t.Fatal("accepted outdated proposal")
	}
	edit.Revision = final.Revision
	edit.Goal = "Overwrite stale code"
	write(t, r, "main.go", "package demo\nfunc Read(){println(1)}\nfunc Write(){}")
	if _, err := ApplyIntent(r, edit); err == nil {
		t.Fatal("accepted after source edit")
	}
	changed := scan(t, r)
	if changed.Project.Nodes[id].Implementation != final.Implementation || changed.Project.Nodes[id].Revision == final.Revision {
		t.Fatal("source revision")
	}
	if changed.Base != accepted.Base {
		t.Fatal("stale edit changed manifest")
	}
	edit.Revision = changed.Project.Nodes[id].Revision
	edit.Branch = "other"
	if _, err := ApplyIntent(r, edit); err == nil {
		t.Fatal("cross-branch proposal")
	}
}
func TestConcurrentSave(t *testing.T) {
	r := fixture(t)
	s := save(t, r, scan(t, r))
	a, b := scan(t, r), scan(t, r)
	a.Project.Add(s.Project.Root, "first")
	b.Project.Add(s.Project.Root, "second")
	results := make(chan error, 2)
	for _, snap := range []Snapshot{a, b} {
		go func(root *os.Root, s Snapshot) { _, err := Save(root, s); results <- err }(r, snap)
	}
	if (<-results == nil) == (<-results == nil) {
		t.Fatal("expected one winning save")
	}
}
