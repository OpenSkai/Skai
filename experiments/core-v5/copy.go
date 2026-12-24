package skai

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// The project file is a copy of a top-level instance and everything it owns,
// for people and other tools. Nothing is ever read back from it.

type copied struct {
	Instance string   `json:"instance"`
	Program  string   `json:"program"`
	Revision int      `json:"revision"`
	Changes  []Raw    `json:"changes"`
	Children []copied `json:"children,omitempty"`
}

// extent says how much of an instance a copy covers. Changes and children are
// only ever appended, so any earlier state is a prefix of both.
type extent struct {
	Revision int
	Children []extent
}

func (s *Supervisor) extentNow(path string) extent {
	inst := s.instances[path]
	e := extent{Revision: len(inst.changes)}
	for _, name := range inst.children {
		e.Children = append(e.Children, s.extentNow(path+"/"+name))
	}
	return e
}

func (s *Supervisor) render(path string, e extent) (c copied, ok bool) {
	inst := s.instances[path]
	if e.Revision < 0 || e.Revision > len(inst.changes) || len(e.Children) > len(inst.children) {
		return c, false
	}
	c = copied{Instance: localName(path), Program: inst.program, Revision: e.Revision, Changes: []Raw{}}
	for _, change := range inst.changes[:e.Revision] {
		c.Changes = append(c.Changes, change.Value)
	}
	for i, child := range e.Children {
		k, ok := s.render(path+"/"+inst.children[i], child)
		if !ok {
			return c, false
		}
		c.Children = append(c.Children, k)
	}
	return c, true
}

func (s *Supervisor) copyPath(name string) string {
	return filepath.Join(s.project, name+".skai.json")
}

// inspectCopy recognises Skai's own work by rendering the revisions the file
// claims and comparing bytes. Everything else is a conflict.
func (s *Supervisor) inspectCopy(name string) (raw []byte, conflict bool) {
	info, err := os.Lstat(s.copyPath(name))
	if errors.Is(err, os.ErrNotExist) {
		return nil, false
	}
	if err != nil || !info.Mode().IsRegular() {
		return nil, true
	}
	raw, err = os.ReadFile(s.copyPath(name))
	var claim extent
	if err != nil || json.Unmarshal(raw, &claim) != nil {
		return raw, true
	}
	c, ok := s.render(name, claim)
	return raw, !ok || !bytes.Equal(raw, copyBytes(c))
}

func copyBytes(c copied) []byte { return append(encode(c), '\n') }

// refreshCopy replaces a missing or outdated copy. The journal must already
// be flushed.
func (s *Supervisor) refreshCopy(name string) error {
	raw, conflict := s.inspectCopy(name)
	if conflict {
		s.report("%s was changed outside Skai, leaving it alone", s.copyPath(name))
		return nil
	}
	c, _ := s.render(name, s.extentNow(name))
	want := copyBytes(c)
	if bytes.Equal(raw, want) {
		return nil
	}
	// A fixed name: a copy left by a kill is overwritten next time.
	temp := filepath.Join(s.project, "."+name+".skai.json.tmp")
	f, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(want)
	if err == nil {
		err = f.Sync()
	}
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	s.steps.hit()
	if err = os.Rename(temp, s.copyPath(name)); err != nil {
		return err
	}
	s.steps.hit()
	return syncDir(s.project)
}
