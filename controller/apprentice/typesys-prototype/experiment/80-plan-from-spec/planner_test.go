package plan

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	policy "skyra/typesys-prototype/experiment/81-image-context"
	"testing"
)

func TestGenerate(t *testing.T) {
	md, err := os.ReadFile("example/spec.md")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("example/tree.yaml")
	if err != nil {
		t.Fatal(err)
	}
	tree, trace, err := Generate("example", func(s string) (string, error) {
		if s != string(md) {
			t.Fatalf("wrong input %q", s)
		}
		return string(raw), nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(trace.Turns[0].Calls) != 2 || trace.Node.Image != "act" || len(tree.Children) != 2 {
		t.Fatal("unexpected planner run")
	}
	if _, err := trace.Replay(policy.Act(), "plan"); err != nil {
		t.Fatal(err)
	}
	if _, err := images.Boot(trace.Node, policy.Act()); err == nil {
		t.Fatal("plan leaked")
	}
	data, err := tree.YAML()
	if err != nil {
		t.Fatal(err)
	}
	again, err := Load(data)
	if err != nil || !reflect.DeepEqual(tree, again) {
		t.Fatalf("round trip %v %s", err, data)
	}
	if _, err := Boot(tree.Children[1]); err != nil {
		t.Fatal(err)
	}
}
func TestInvalid(t *testing.T) {
	for _, bad := range []string{"", "image: unknown", "image: act\nexecutables: [plan]", "image: act\nexecutables: []\nextra: 1", "image: act\nexecutables: [bash]", "image: act\nexecutables: []\n---\n{}"} {
		if _, err := Load([]byte("goal: test\ndirectory: .\n" + bad)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}

	for _, child := range []string{
		"directory: project, executables: [cat]",
		"directory: sibling, executables: []",
	} {
		s := "goal: test\ndirectory: project\nimage: act\nexecutables: []\nchildren:\n  - {goal: sub, image: act, " + child + "}"
		if _, err := Load([]byte(s)); err == nil {
			t.Fatal(child)
		}
	}
}
func TestFailure(t *testing.T) {
	dir := t.TempDir()
	never := func(string) (string, error) { t.Fatal("unexpected model call"); return "", nil }
	if _, _, err := Generate(dir, never); err == nil {
		t.Fatal("missing spec")
	}
	if err := os.WriteFile(filepath.Join(dir, "spec.md"), []byte("  "), 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Generate(dir, never); err == nil {
		t.Fatal("empty spec")
	}
	for _, model := range []Propose{
		func(string) (string, error) { return "", errors.New("provider unavailable") },
		func(string) (string, error) { return "goal: incomplete", nil },
	} {
		_, trace, err := Generate("example", model)
		if err == nil || trace.Turns[0].End.Kind == "done" {
			t.Fatal("accepted failed plan")
		}
	}
}
func TestThink(t *testing.T) {
	tree, err := Load([]byte("goal: discuss\ndirectory: .\nimage: think\nexecutables: []"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Boot(tree); err != nil {
		t.Fatal(err)
	}
	if _, err := images.Boot(tree.Node, policy.Act()); err == nil {
		t.Fatal("mismatched image")
	}
}
