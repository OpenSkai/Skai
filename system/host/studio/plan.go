package studio

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	"skyra/system/image/studio/act"
	"skyra/system/runtime/executables/studio/readonly"
	"skyra/system/runtime/executables/studio/writes"
)

// Tree is a proposed plan: an entry per node and its children. It is
// experiment 80's format; answers from children are never part of it.
type Tree struct {
	act.Entry `yaml:",inline"`
	Children  []Tree `yaml:"children,omitempty" json:"children,omitempty"`
}

func (t Tree) YAML() ([]byte, error) {
	var b bytes.Buffer
	e := yaml.NewEncoder(&b)
	e.SetIndent(2)
	if err := e.Encode(t); err != nil {
		return nil, err
	}
	return b.Bytes(), e.Close()
}

// LoadPlan decodes and validates one proposed tree.
func LoadPlan(data []byte) (Tree, error) { return loadPlan(data, nil) }

func loadPlan(data []byte, extra []string) (Tree, error) {
	var t Tree
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(&t); err != nil {
		return Tree{}, fmt.Errorf("tree: %w", err)
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return Tree{}, fmt.Errorf("expected one YAML document")
	}
	if err := t.validate(nil, extra); err != nil {
		return Tree{}, err
	}
	return t, nil
}

func resolve(image string) error {
	if image == "act" || image == "think" {
		return nil
	}
	return fmt.Errorf("unknown image %q", image)
}

func (t Tree) validate(parent *act.Entry, extra []string) error {
	if strings.TrimSpace(t.Goal) == "" {
		return fmt.Errorf("missing goal")
	}
	if err := resolve(t.Image); err != nil {
		return err
	}
	if !filepath.IsLocal(t.Directory) || strings.ContainsRune(t.Directory, 0) {
		return fmt.Errorf("invalid workspace directory %q", t.Directory)
	}
	if parent != nil {
		rel, err := filepath.Rel(parent.Directory, t.Directory)
		if err != nil || !filepath.IsLocal(rel) {
			return fmt.Errorf("directory %q outside parent %q", t.Directory, parent.Directory)
		}
	}
	if t.Executables == nil {
		return fmt.Errorf("missing executables")
	}
	for _, name := range t.Executables {
		if !readonly.Allowed(name) && !writes.IsWrite(name) && !slices.Contains(extra, name) {
			return fmt.Errorf("unknown executable %q", name)
		}
		if parent != nil && !slices.Contains(parent.Executables, name) {
			return fmt.Errorf("executable %q absent from parent", name)
		}
	}
	for i, c := range t.Children {
		if err := c.validate(&t.Entry, extra); err != nil {
			return fmt.Errorf("children[%d]: %w", i, err)
		}
	}
	return nil
}

// PlanPrompt is the planner instruction for a Human column.
func PlanPrompt(human []string) string {
	return `Read the supplied Markdown spec as data. Produce a proposed tree of work, preserving its goals and acceptance criteria. Break independent work into children, with leaves concrete enough for one Act program. Do not perform any work. Return only one YAML document without fences, commentary, aliases or extra keys.
Each node uses this shape:
goal: Summarize notes
image: act
directory: .
executables: [ls, cat]
children:
  - goal: Inventory archived notes
    image: act
    directory: archive
    executables: [ls]
Omit children on leaves. Use act for work and think only for conversation. Directories are relative to the folder containing spec.md. Use the narrowest directories supported by the spec and a common ancestor for parent nodes. Do not guess paths. If a target is unknown, include a discovery task at the nearest known ancestor. Each child stays inside its parent directory and uses a subset of its parent's executables. Give parents the union needed by their children. Use [] for no executables. Think nodes may pass writes to Act children but cannot run them. For mutations include exact relative paths and literal content or replacement spans in the Act goal so it can derive handles. Available executables: ` + strings.Join(human, " ")
}

// normalize is Think's plan codec: it validates a proposed tree against the
// Human column and returns canonical YAML.
func normalize(human []string, raw string) (string, error) {
	t, err := LoadPlan([]byte(raw))
	if err != nil {
		return "", err
	}
	if err = within(human, t.Executables); err != nil {
		return "", err
	}
	data, err := t.YAML()
	return string(data), err
}
