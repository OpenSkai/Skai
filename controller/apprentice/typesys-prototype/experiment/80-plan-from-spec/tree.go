// Package plan loads a proposed tree and boots individual nodes on trusted images.
package plan

import (
	"bytes"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	policy "skyra/typesys-prototype/experiment/81-image-context"
	refs "skyra/typesys-prototype/experiment/82-think-references"
	writes "skyra/typesys-prototype/experiment/85-first-writes"
	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly"
)

type Tree struct {
	node.Node `yaml:",inline"`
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

func Load(data []byte) (Tree, error) { return load(data, nil) }

func load(data []byte, extra []string) (Tree, error) {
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

func resolve(image string) (images.Image, error) {
	switch image {
	case "act":
		return policy.Act(), nil
	case "think":
		return refs.Think(), nil
	}
	return images.Image{}, fmt.Errorf("unknown image %q", image)
}

func (t Tree) validate(parent *node.Node, extra []string) error {
	if strings.TrimSpace(t.Goal) == "" {
		return fmt.Errorf("missing goal")
	}
	if _, err := resolve(t.Image); err != nil {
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
		if err := c.validate(&t.Node, extra); err != nil {
			return fmt.Errorf("children[%d]: %w", i, err)
		}
	}
	return nil
}

// Boot initializes only the root controller. It performs no filesystem or model calls.
func Boot(t Tree) (*images.Runtime, error) { return boot(t, ".", nil) }
func boot(t Tree, workspace string, extra []string) (*images.Runtime, error) {
	if err := t.validate(nil, extra); err != nil {
		return nil, err
	}
	image, err := resolve(t.Image)
	if err != nil {
		return nil, err
	}
	t.Directory = filepath.Join(workspace, t.Directory)
	return images.Boot(writes.Local(t.Node), image, append(extra, writes.Names()...)...)
}
