// Package handles separates process resources from frame-local rights.
// A binding names a workspace path, either a file or a directory. Rights on a
// directory binding apply to every path beneath it.
package handles

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
)

type Binding struct {
	FD     int
	Path   string
	Rights []string
}

type Resource struct {
	Path       string
	References int
}
type Table map[string]Resource
type Descriptors map[int]Binding

func (t Table) Bind(bindings []Binding) (Descriptors, error) {
	d := Descriptors{}
	for _, b := range bindings {
		if !fs.ValidPath(b.Path) || b.FD < 3 || d[b.FD].Path != "" {
			return nil, fmt.Errorf("invalid or repeated fd %d", b.FD)
		}
		b.Rights = slices.Clone(b.Rights)
		d[b.FD] = b
	}
	for _, b := range d {
		t.retain(b.Path)
	}
	return d, nil
}

func (t Table) retain(name string) {
	r := t[name]
	r.Path = name
	r.References++
	t[name] = r
}

func (t Table) Release(d Descriptors) {
	for _, b := range d {
		r := t[b.Path]
		r.References--
		if r.References <= 0 {
			delete(t, b.Path)
		} else {
			t[b.Path] = r
		}
	}
}

// Beneath joins a descriptor path and a relative operand. The operand must be
// a valid, unrooted, slash-separated path with no "." or ".." elements, so the
// result can never leave base. An empty operand names base itself.
func Beneath(base, rel string) (string, error) {
	if rel == "" || rel == "." {
		return base, nil
	}
	if !fs.ValidPath(rel) {
		return "", fmt.Errorf("path %q escapes its descriptor", rel)
	}
	return path.Join(base, rel), nil
}

func (t Table) lookup(d Descriptors, fd int) (Binding, error) {
	b, ok := d[fd]
	if !ok || t[b.Path].References <= 0 {
		return Binding{}, fmt.Errorf("fd %d is not bound in this frame", fd)
	}
	return b, nil
}

// Open derives a frame-local descriptor for rel beneath fd. The new rights
// must be a nonempty subset of the parent's. Open is logical: it changes only
// the descriptor table, so replay derives it without touching the disk.
func (t Table) Open(d Descriptors, fd int, rel string, rights []string) (int, error) {
	b, err := t.lookup(d, fd)
	if err != nil {
		return 0, err
	}
	name, err := Beneath(b.Path, rel)
	if err != nil {
		return 0, err
	}
	if len(rights) == 0 {
		return 0, errors.New("open requires at least one right")
	}
	for _, r := range rights {
		if !slices.Contains(b.Rights, r) {
			return 0, fmt.Errorf("fd %d cannot grant %s", fd, r)
		}
	}
	next := 3
	for n := range d {
		next = max(next, n+1)
	}
	rights = slices.Clone(rights)
	slices.Sort(rights)
	d[next] = Binding{FD: next, Path: name, Rights: slices.Compact(rights)}
	t.retain(name)
	return next, nil
}

// Resolve checks every required right on fd and returns the workspace path
// for rel beneath it.
func (t Table) Resolve(d Descriptors, fd int, rel string, rights ...string) (string, error) {
	b, err := t.lookup(d, fd)
	if err != nil {
		return "", err
	}
	if len(rights) == 0 {
		return "", errors.New("operation declares no descriptor right")
	}
	for _, r := range rights {
		if !slices.Contains(b.Rights, r) {
			return "", fmt.Errorf("fd %d denies %s", fd, r)
		}
	}
	return Beneath(b.Path, rel)
}
