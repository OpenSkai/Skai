package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sample = `goal: Report answers
image: act
directory: .
executables: [cat]
children:
  - goal: Read old.md
    image: act
    directory: notes
    executables: [cat]
  - goal: Discuss
    image: think
    directory: .
    executables: []
`

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
}

func TestHumanHandoff(t *testing.T) {
	dir := t.TempDir()
	spec := filepath.Join(dir, "spec.md")
	put(t, spec, "make a tree")
	calls := 0
	loader := NewLoader(func() (Session, error) {
		return Session{Close: func() {}, Ask: func(system, input string) (string, error) {
			calls++
			switch calls {
			case 1:
				if input != "make a tree" {
					t.Fatal(input)
				}
				return sample, nil
			case 2:
				if !strings.Contains(system, "new.md") {
					t.Fatal("lost edit")
				}
				return `a = tools.cat(words(received.goal,"new.md"))
done(a.stdout,received.goal,a.stdout)`, nil
			case 3:
				return `{"message":"second"}`, nil
			case 4:
				if !strings.Contains(system, `"results":["first","second"]`) {
					t.Fatal(system)
				}
				return `done(received.results,received.goal,received.results)`, nil
			}
			t.Fatal("extra model request")
			return "", nil
		}}, nil
	})
	ref, err := loader.Run("plan", spec)
	if err != nil || calls != 1 || filepath.Dir(ref) != dir {
		t.Fatalf("%v %d %s", err, calls, ref)
	}
	raw, err := os.ReadFile(ref)
	if err != nil {
		t.Fatal(err)
	}
	put(t, ref, strings.Replace(string(raw), "old.md", "new.md", 1))
	if err := os.Mkdir(filepath.Join(dir, "notes"), 0700); err != nil {
		t.Fatal(err)
	}
	put(t, filepath.Join(dir, "notes", "new.md"), "first")
	result, err := loader.Run(ref)
	if err != nil || result != "first\nsecond" {
		t.Fatalf("%q %v", result, err)
	}
}

func TestStopOnFailure(t *testing.T) {
	dir := t.TempDir()
	ref := filepath.Join(dir, "tree.yaml")
	calls := 0
	loader := NewLoader(func() (Session, error) {
		calls++
		return Session{Close: func() {}, Ask: func(string, string) (string, error) { return "give_up()", nil }}, nil
	})
	put(t, ref, strings.Replace(sample, "image: think", "image: unknown", 1))
	if _, err := loader.Run(ref); err == nil || calls != 0 {
		t.Fatal("ran invalid tree")
	}
	put(t, ref, sample)
	notes := filepath.Join(dir, "notes")
	if err := os.Symlink(t.TempDir(), notes); err != nil {
		t.Fatal(err)
	}
	if _, err := loader.Run(ref); err == nil || calls != 0 {
		t.Fatal("escaped root")
	}
	if err := os.Remove(notes); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(notes, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := loader.Run(ref); err == nil || calls != 1 {
		t.Fatalf("continued after failure %v %d", err, calls)
	}
}
