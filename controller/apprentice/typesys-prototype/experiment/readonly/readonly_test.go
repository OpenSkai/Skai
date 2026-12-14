package readonly

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"skyra/typesys-prototype/experiment/node"
)

func TestReaders(t *testing.T) {
	dir := t.TempDir()
	const file = "one file"
	if err := os.WriteFile(filepath.Join(dir, file), []byte("hello\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := Open(node.Node{Directory: dir, Executables: strings.Fields(Names)})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, name := range strings.Fields(Names) {
		args := []string{name, file}
		switch name {
		case "ls", "du", "pwd":
			args = args[:1]
		case "grep":
			args = []string{name, "hello", file}
		}
		o := s.Exec(node.Exec{Directory: dir, Argv: args})
		if o.Exit != 0 || o.Stdout == "" {
			t.Errorf("%s: %+v", name, o)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, file), []byte(strings.Repeat("a", maxOutput+1)), 0600); err != nil {
		t.Fatal(err)
	}
	if o := s.Exec(node.Exec{Directory: dir, Argv: []string{"cat", file}}); o.Exit == 0 || o.Stdout != "" {
		t.Fatal("oversized output accepted")
	}
}

func TestConfinement(t *testing.T) {
	outside, dir := t.TempDir(), t.TempDir()
	other := filepath.Join(outside, "other")
	if err := os.WriteFile(other, []byte("outside"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	n := node.Node{Directory: dir, Executables: []string{"cat"}}
	s, err := Open(n)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	n.Executables[0] = "ls"
	for _, args := range [][]string{nil, {"ls"}, {"cat", "link"}, {"cat", other}, {"cat", "../other"}, {"cat", "-o", "file"}, {"bash"}} {
		if o := s.Exec(node.Exec{Directory: dir, Argv: args}); o.Exit == 0 || o.Stdout != "" {
			t.Fatalf("%v: %+v", args, o)
		}
	}
}

func TestOriginCannotExpandGrant(t *testing.T) {
	root, outside := t.TempDir(), t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "escape")); err != nil {
		t.Fatal(err)
	}
	s, err := Open(node.Node{Directory: root, Executables: []string{"ls"}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, origin := range []string{outside, filepath.Join(root, "escape")} {
		for _, name := range []string{"ls", "cd"} {
			r := s.Exec(node.Exec{Directory: root, Argv: []string{name, "."}, Origins: []string{"", origin}})
			if r.Exit == 0 {
				t.Fatalf("accepted %q with %s", origin, name)
			}
		}
	}
}

func TestDriverChecksFlags(t *testing.T) {
	root := t.TempDir()
	s, err := Open(node.Node{Directory: root, Executables: []string{"grep"}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, flag := range []string{"-f", "-r", "--help", "-in", "-", "path"} {
		result := s.Exec(node.Exec{Directory: root, Argv: []string{"grep", flag, "abc", "file"}, FlagCount: 1})
		if result.Exit == 0 || !strings.Contains(result.Stderr, "unsupported flag") {
			t.Fatal(flag, result)
		}
	}
}

func TestDashPathHint(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(node.Node{Directory: dir, Executables: []string{"ls"}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ls := func(path string) node.Observation {
		return s.Exec(node.Exec{Directory: dir, Argv: []string{"ls", path}})
	}
	if o := ls("-la"); o.Exit == 0 || !strings.Contains(o.Stderr, "tools.ls.flags.l, tools.ls.flags.a") || strings.Contains(o.Stderr, "statat") {
		t.Fatal(o)
	}
	for _, path := range []string{"-az", "./-la", "missing"} {
		if o := ls(path); o.Exit == 0 || strings.Contains(o.Stderr, "flags") || strings.Contains(o.Stderr, "statat") {
			t.Fatal(o)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "-la"), 0700); err != nil {
		t.Fatal(err)
	}
	if o := ls("-la"); o.Exit != 0 {
		t.Fatal(o)
	}
}
