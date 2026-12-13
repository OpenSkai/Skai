package project

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	plan "skyra/typesys-prototype/experiment/87-workspace-plan"
	"slices"
	"strings"
	"syscall"
	"unicode/utf8"
)

const Manifest = ".skyra/project.json"

type Snapshot struct {
	Project    Project `json:"project"`
	Base       string  `json:"base"`
	Branch     string  `json:"branch"`
	Head       string  `json:"head"`
	Historical bool    `json:"historical"`
}

func git(r *os.Root, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = r.Name()
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	data, err := cmd.Output()
	if e, ok := err.(*exec.ExitError); ok {
		return nil, fmt.Errorf("git: %s", strings.TrimSpace(string(e.Stderr)))
	}
	return data, err
}
func gitText(r *os.Root, args ...string) string {
	b, _ := git(r, args...)
	return strings.TrimSuffix(string(b), "\n")
}
func current(r *os.Root) Snapshot {
	return Snapshot{Head: gitText(r, "rev-parse", "--verify", "HEAD"), Branch: gitText(r, "symbolic-ref", "--quiet", "--short", "HEAD")}
}
func load(r *os.Root) ([]byte, error) {
	d, err := r.Lstat(".skyra")
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !d.IsDir() {
		return nil, errors.New(".skyra must be a directory")
	}
	info, err := r.Lstat(Manifest)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("invalid project file")
	}
	return r.ReadFile(Manifest)
}
func decode(data []byte) (Project, error) {
	var p Project
	if err := json.Unmarshal(data, &p); err != nil {
		return p, err
	}
	if err := p.Validate(); err != nil {
		return p, err
	}
	// Runtime 101 saved the accepted tree and proposal together but omitted
	// per-node revisions. Recover them before Scan refreshes the working tree.
	for id, c := range p.Commits {
		if c.Proposal.Batch == "" || c.Applied != nil || c.Decision.Status != "accepted" {
			continue
		}
		c.Applied = map[string]string{}
		for _, change := range c.Proposal.Changes {
			n := p.Nodes[change.Node]
			code := p.Implementations[n.Implementation]
			if change.Source == nil || change.Source.Intent != p.Intents[n.Intent] || code.Digest != change.ProposedID {
				continue
			}
			var children []string
			for child, slot := range p.Nodes {
				if slot.Parent == change.Node {
					children = append(children, child)
				}
			}
			slices.Sort(children)
			code.Digest = change.PreviousID
			if nodeRevision(change.Node, n, children, code) == change.Revision {
				c.Applied[change.Node] = n.Revision
			}
		}
		p.Commits[id] = c
	}
	return p, nil
}

func Scan(r *os.Root) (Snapshot, error) {
	s := current(r)
	b, err := load(r)
	if err != nil {
		return s, err
	}
	if b == nil {
		s.Project = New(filepath.Base(r.Name()))
	} else {
		s.Base = digest(b)
		s.Project, err = decode(b)
		if err != nil {
			return s, err
		}
	}
	found, err := discover(r, s.Head != "" || s.Branch != "")
	if err != nil {
		return s, err
	}
	s.Project.refresh(found)
	s.Project.revise()
	return s, s.Project.Validate()
}

func Show(r *os.Root, ref string) (Snapshot, error) {
	s := Snapshot{Historical: true, Branch: ref}
	head, err := git(r, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return s, err
	}
	s.Head = strings.TrimSpace(string(head))
	b, err := git(r, "cat-file", "blob", s.Head+":./"+Manifest)
	if err != nil {
		return s, fmt.Errorf("no saved project at %q: %w", ref, err)
	}
	s.Project, err = decode(b)
	if err == nil {
		s.Project.revise()
	}
	return s, err
}

func Save(r *os.Root, s Snapshot) (Snapshot, error) {
	if s.Historical {
		return s, errors.New("historical projects are read-only")
	}
	if err := s.Project.Validate(); err != nil {
		return s, err
	}
	if err := r.Mkdir(".skyra", 0755); err != nil && !os.IsExist(err) {
		return s, err
	}
	return withLock(r, func() (Snapshot, error) { return saveLocked(r, s, nil) })
}
func withLock(r *os.Root, run func() (Snapshot, error)) (s Snapshot, err error) {
	// Serialize the compare-and-rename across Studio helper processes.
	dir, err := r.Open(".skyra")
	if err != nil {
		return s, err
	}
	defer dir.Close()
	if err = syscall.Flock(int(dir.Fd()), syscall.LOCK_EX); err != nil {
		return s, err
	}
	defer syscall.Flock(int(dir.Fd()), syscall.LOCK_UN)
	return run()
}
func saveLocked(r *os.Root, s Snapshot, commit *Commit) (Snapshot, error) {
	s.Project.Commits = nil
	b, err := load(r)
	if err != nil {
		return s, err
	}
	if b != nil && digest(b) != s.Base || b == nil && s.Base != "" {
		return s, errors.New("project changed on disk, reload before saving")
	}
	now := current(r)
	if now.Head != s.Head || now.Branch != s.Branch {
		return s, errors.New("Git revision changed, reload before saving")
	}
	if b != nil {
		prior, err := decode(b)
		if err != nil {
			return s, err
		}
		if s.Project.ID != prior.ID {
			return s, errors.New("different project identity")
		}
		s.Project.Commits = prior.Commits
		for id, goal := range prior.Intents {
			if s.Project.Intents[id] != goal {
				return s, errors.New("cannot remove an immutable intent")
			}
		}
	}
	s.Project.revise()
	if commit != nil {
		if s.Project.Commits == nil {
			s.Project.Commits = map[string]Commit{}
		}
		s.Project.Commits[commit.Proposal.ID] = *commit
	}
	data, err := json.MarshalIndent(s.Project, "", "  ")
	if err != nil {
		return s, err
	}
	data = append(data, '\n')
	tmp := ".skyra/" + rand.Text()
	f, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		return s, err
	}
	defer r.Remove(tmp)
	_, err = f.Write(data)
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err == nil {
		err = r.Rename(tmp, Manifest)
	}
	if err != nil {
		return s, err
	}
	s.Base = digest(data)
	return s, nil
}

func Source(r *os.Root, i Implementation, ref string) (string, error) {
	text, err := VerifiedSource(r, i, ref)
	if len(text) > 64000 {
		text = text[:64000] + "\n… Preview truncated"
	}
	return text, err
}

// VerifiedSource checks the complete file before static analysis.
func VerifiedSource(r *os.Root, i Implementation, ref string) (string, error) {
	if i.Missing || !local(i.Path) {
		return "", errors.New("implementation unavailable")
	}
	var data []byte
	var err error
	const limit = 8 << 20
	if ref != "" {
		if len(ref) != 40 && len(ref) != 64 || strings.Trim(ref, "0123456789abcdef") != "" {
			return "", errors.New("invalid commit")
		}
		data, err = git(r, "cat-file", "blob", ref+":./"+i.Path)
	} else {
		info, e := r.Lstat(i.Path)
		if e != nil {
			return "", e
		}
		if !info.Mode().IsRegular() {
			return "", errors.New("expected regular file")
		}
		f, e := r.Open(i.Path)
		if e != nil {
			return "", e
		}
		defer f.Close()
		data, err = io.ReadAll(io.LimitReader(f, limit+1))
	}
	if err != nil {
		return "", err
	}
	if len(data) > limit {
		return "", errors.New("file exceeds 8 MiB preview limit")
	}
	if i.Symbol != "" {
		data = plan.ParseGo(data).Declarations[i.Symbol].Code
	}
	if data == nil || digest(data) != i.Digest {
		return "", errors.New("source changed or missing, refresh the project")
	}
	if bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return "", errors.New("binary file")
	}

	return string(data), nil
}
