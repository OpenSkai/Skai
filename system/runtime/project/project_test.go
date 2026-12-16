package project

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T) *os.Root {
	t.Helper()
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { r.Close() })
	return r
}
func write(t *testing.T, r *os.Root, path, text string) {
	t.Helper()
	if err := r.WriteFile(path, []byte(text), 0644); err != nil {
		t.Fatal(err)
	}
}
func scan(t *testing.T, r *os.Root) Snapshot {
	t.Helper()
	s, err := Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func save(t *testing.T, r *os.Root, s Snapshot) Snapshot {
	t.Helper()
	saved, err := Save(r, s)
	if err != nil {
		t.Fatal(err)
	}
	return saved
}
func find(t *testing.T, p Project, name string) (string, Node) {
	t.Helper()
	for id, n := range p.Nodes {
		if n.Name == name {
			return id, n
		}
	}
	t.Fatal("no node", name)
	return "", Node{}
}

func TestLineage(t *testing.T) {
	r := fixture(t)
	const body = "package a\ntype Box[T any] struct{}\nfunc (b *Box[T]) Get() int {return 1}"
	write(t, r, "a.go", body)
	s := scan(t, r)
	if _, err := r.Stat(Manifest); !os.IsNotExist(err) {
		t.Fatal("preview persisted")
	}
	id, n := find(t, s.Project, "Box.Get")
	i := s.Project.Implementations[n.Implementation]
	if src, err := Source(r, i, ""); err != nil || !strings.HasPrefix(src, "func (b") {
		t.Fatal(src, err)
	}
	other := s.Project.Add(s.Project.Root, "unfilled")
	for _, key := range []string{id, other} {
		if err := s.Project.SetIntent(key, "Get the value"); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.Project.Intents) != 1 {
		t.Fatal("not reused")
	}
	old := s.Project.Nodes[id].Intent
	s = save(t, r, s)
	write(t, r, "a.go", strings.Replace(body, "1", "2", 1))
	if _, err := Source(r, i, ""); err == nil {
		t.Fatal("stale preview")
	}
	updated := scan(t, r)
	if updated.Project.Nodes[id].Implementation != n.Implementation || updated.Project.Implementations[n.Implementation].Digest == i.Digest {
		t.Fatal("lost identity or stale version")
	}
	updated.Project.SetIntent(id, "Return the updated value")
	save(t, r, updated)
	if _, err := Save(r, s); err == nil {
		t.Fatal("old draft overwrote new project")
	}
	if err := r.Rename("a.go", "moved.go"); err != nil {
		t.Fatal(err)
	}
	moved := scan(t, r)
	if moved.Project.Implementations[n.Implementation].Path != "moved.go" || moved.Project.Nodes[id].Intent == old || moved.Project.Nodes[other].Intent != old {
		t.Fatal(moved.Project)
	}
	save(t, r, moved)
	if err := r.Remove("moved.go"); err != nil {
		t.Fatal(err)
	}
	missing := scan(t, r)
	if !missing.Project.Implementations[n.Implementation].Missing || missing.Project.Nodes[id].Intent == "" {
		t.Fatal("lost missing slot")
	}
	missing.Project.Intents[old] = "altered"
	if _, err := Save(r, missing); err == nil {
		t.Fatal("accepted tampering")
	}
}

func TestBranches(t *testing.T) {
	r := fixture(t)
	cmd := func(args ...string) {
		t.Helper()
		if _, err := git(r, args...); err != nil {
			t.Fatal(err)
		}
	}
	cmd("init", "-q", "-b", "main")
	cmd("config", "user.name", "Skyra Test")
	cmd("config", "user.email", "test@example.invalid")
	cmd("config", "commit.gpgsign", "false")
	write(t, r, ".gitignore", "ignored\n")
	write(t, r, "ignored", "secret")
	write(t, r, "main.txt", "original")
	if err := os.Symlink(filepath.Join(r.Name(), "ignored"), filepath.Join(r.Name(), "link")); err != nil {
		t.Fatal(err)
	}
	s := scan(t, r)
	if len(s.Project.Implementations) != 2 {
		t.Fatal(s.Project)
	}
	id, n := find(t, s.Project, "main.txt")
	s.Project.SetIntent(id, "First")
	s = save(t, r, s)
	cmd("add", ".")
	cmd("commit", "-qm", "initial")
	cmd("checkout", "-qb", "next")
	if _, err := Save(r, s); err == nil {
		t.Fatal("accepted stale branch")
	}
	write(t, r, "main.txt", "second")
	next := scan(t, r)
	next.Project.SetIntent(id, "Second")
	save(t, r, next)
	cmd("add", ".")
	cmd("commit", "-qm", "second")
	for ref, want := range map[string]string{"main": "original", "HEAD": "second"} {
		snapshot, err := Show(r, ref)
		if err != nil {
			t.Fatal(err)
		}
		if snapshot.Project.Nodes[id].Implementation != n.Implementation {
			t.Fatal("identity changed")
		}
		text, err := Source(r, snapshot.Project.Implementations[n.Implementation], snapshot.Head)
		if err != nil || text != want {
			t.Fatal(text, err)
		}
		if _, err := Save(r, snapshot); err == nil {
			t.Fatal("historical save")
		}
	}
}

func TestExplicitRelinkAfterRewrite(t *testing.T) {
	r := fixture(t)
	write(t, r, "before.py", "print(1)")
	s := scan(t, r)
	slot, node := find(t, s.Project, "before.py")
	extra := s.Project.Add(s.Project.Root, "shared")
	n := s.Project.Nodes[extra]
	n.Implementation = node.Implementation
	s.Project.Nodes[extra] = n
	save(t, r, s)
	if err := r.Remove("before.py"); err != nil {
		t.Fatal(err)
	}
	write(t, r, "after.swift", "print(2)")
	s = scan(t, r)
	if !s.Project.Implementations[node.Implementation].Missing {
		t.Fatal("assumed a rewrite was a rename")
	}
	_, target := find(t, s.Project, "after.swift")
	s.Project.Implementations[node.Implementation] = s.Project.Implementations[target.Implementation]
	save(t, r, s)
	s = scan(t, r)
	for _, id := range []string{slot, extra} {
		impl := s.Project.Nodes[id].Implementation
		if impl != node.Implementation || s.Project.Implementations[impl].Path != "after.swift" {
			t.Fatal("lost shared lineage")
		}
	}
}
