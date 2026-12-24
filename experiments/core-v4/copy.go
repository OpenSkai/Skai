package skai

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// The project file is a copy of an instance for people and other tools.
// Nothing is ever read back from it.

func (s *Supervisor) copyPath(inst *Instance) string {
	return filepath.Join(s.project, inst.name+".skai.json")
}

func renderCopy(inst *Instance, revision int) []byte {
	changes := make([]Raw, revision)
	for i := range changes {
		changes[i] = inst.changes[i].Value
	}
	return append(encode(struct {
		Instance string `json:"instance"`
		Program  string `json:"program"`
		Revision int    `json:"revision"`
		Changes  []Raw  `json:"changes"`
	}{inst.name, inst.program, revision, changes}), '\n')
}

// inspectCopy recognises Skai's own work by rendering the revision the file
// claims and comparing bytes. Everything else is a conflict.
func (s *Supervisor) inspectCopy(inst *Instance) (current, conflict bool) {
	info, err := os.Lstat(s.copyPath(inst))
	if errors.Is(err, os.ErrNotExist) {
		return false, false
	}
	if err != nil || !info.Mode().IsRegular() {
		return false, true
	}
	raw, err := os.ReadFile(s.copyPath(inst))
	var claim struct{ Revision int }
	if err != nil || json.Unmarshal(raw, &claim) != nil ||
		claim.Revision < 0 || claim.Revision > len(inst.changes) ||
		!bytes.Equal(raw, renderCopy(inst, claim.Revision)) {
		return false, true
	}
	return claim.Revision == len(inst.changes), false
}

// refreshCopy replaces a missing or outdated copy. The journal must already
// be flushed.
func (s *Supervisor) refreshCopy(inst *Instance) error {
	current, conflict := s.inspectCopy(inst)
	if conflict {
		s.report("%s was changed outside Skai, leaving it alone", s.copyPath(inst))
	}
	if current || conflict {
		return nil
	}
	// A fixed name: a copy left by a kill is overwritten next time.
	temp := filepath.Join(s.project, "."+inst.name+".skai.json.tmp")
	f, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	_, err = f.Write(renderCopy(inst, len(inst.changes)))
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
	if err = os.Rename(temp, s.copyPath(inst)); err != nil {
		return err
	}
	s.steps.hit()
	return syncDir(s.project)
}
