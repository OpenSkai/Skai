// Package handles separates process resources from frame-local rights.
package handles

import (
	"fmt"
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
		if b.Path == "" || b.FD < 3 || d[b.FD].Path != "" {
			return nil, fmt.Errorf("invalid or repeated fd %d", b.FD)
		}
		b.Rights = slices.Clone(b.Rights)
		d[b.FD] = b
	}
	for _, b := range d {
		r := t[b.Path]
		r.Path = b.Path
		r.References++
		t[b.Path] = r
	}
	return d, nil
}

func (t Table) Release(d Descriptors) {
	for _, b := range d {
		r := t[b.Path]
		r.References--
		if r.References == 0 {
			delete(t, b.Path)
		} else {
			t[b.Path] = r
		}
	}
}

func (t Table) Resolve(d Descriptors, fd int, op string) (string, error) {
	b, ok := d[fd]
	if ok && t[b.Path].References > 0 {
		for _, right := range b.Rights {
			if right == op {
				return b.Path, nil
			}
		}
	}
	return "", fmt.Errorf("fd %d denies %s", fd, op)
}
