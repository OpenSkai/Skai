// Package writes extends the read-only driver with workspace mutations.
// The interpreter still emits ordinary Exec requests and holds observations.
package writes

import (
	"crypto/rand"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"skyra/system/image/studio/act"
	"skyra/system/runtime/executables/studio/readonly"
)

func Names() []string          { return []string{"write", "edit", "mkdir"} }
func IsWrite(name string) bool { return slices.Contains(Names(), name) }

const Usage = "tools.write(path, text) creates a new file. tools.edit(path, old, new) replaces one unique nonempty exact match. tools.mkdir(path) creates one directory. Use only granted tools, with handles from words(received.goal, ...), slices, or results. Successful changes return a diff or directory receipt in stdout."

// A Think parent can pass grants down the tree without binding them locally.
func Local(n act.Entry) act.Entry {
	if n.Image == "think" {
		n.Executables = slices.DeleteFunc(slices.Clone(n.Executables), IsWrite)
	}
	return n
}

type Shell struct {
	reader *readonly.Shell
	root   *os.Root
	node   act.Entry
}

func OpenAt(parent *os.Root, n act.Entry) (*Shell, error) {
	n = Local(n)
	n.Executables = slices.Clone(n.Executables)
	read := n
	read.Executables = slices.DeleteFunc(slices.Clone(n.Executables), IsWrite)
	var root *os.Root
	var err error
	if parent == nil {
		root, err = os.OpenRoot(n.Directory)
	} else {
		root, err = parent.OpenRoot(".")
	}
	if err != nil {
		return nil, err
	}
	reader, err := readonly.OpenAt(root, ".", read)
	if err != nil {
		root.Close()
		return nil, err
	}
	return &Shell{reader, root, n}, nil
}
func (s *Shell) Close() error                        { s.reader.Close(); return s.root.Close() }
func (s *Shell) ExecHeld(e act.Exec) act.Observation { return s.reader.ExecHeld(e) }
func (s *Shell) Exec(e act.Exec) act.Observation {
	if len(e.Argv) == 0 || !IsWrite(e.Argv[0]) {
		return s.reader.Exec(e)
	}
	out, err := s.change(e)
	if err != nil {
		return act.Observation{Exit: 1, Stderr: err.Error()}
	}
	return act.Observation{Stdout: out}
}
func (s *Shell) change(e act.Exec) (string, error) {
	name := e.Argv[0]
	if !slices.Contains(s.node.Executables, name) {
		return "", fmt.Errorf("exec outside node grant")
	}
	if e.FlagCount != 0 || len(e.Argv) != map[string]int{"mkdir": 2, "write": 3, "edit": 4}[name] {
		return "", fmt.Errorf("wrong arguments for %s", name)
	}
	path, err := s.reader.ResolvePath(e, 1)
	if err != nil {
		return "", err
	}
	switch name {
	case "mkdir":
		if err := s.root.Mkdir(path, 0755); err != nil {
			return "", err
		}
		return fmt.Sprintf("Created directory %q\n", path), nil
	case "write":
		tmp := filepath.Join(filepath.Dir(path), ".skyra-"+rand.Text())
		f, err := s.root.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
		if err != nil {
			return "", err
		}
		defer s.root.Remove(tmp)
		if err = store(f, e.Argv[2]); err != nil {
			return "", err
		}
		if err = s.root.Link(tmp, path); err != nil {
			return "", err
		}
		return diff(path, "", e.Argv[2], 1, true), nil
	default:
		return s.edit(path, e.Argv[2], e.Argv[3])
	}
}
func store(f *os.File, data string) error {
	_, err := f.WriteString(data)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}
func (s *Shell) edit(path, old, new string) (string, error) {
	if old == "" {
		return "", fmt.Errorf("edit needs a nonempty match")
	}
	info, err := s.root.Lstat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("edit expects a regular file")
	}
	data, err := s.root.ReadFile(path)
	if err != nil {
		return "", err
	}
	before := string(data)
	i := strings.Index(before, old)
	if i < 0 || i != strings.LastIndex(before, old) {
		return "", fmt.Errorf("edit requires exactly one match")
	}
	// Replace the directory entry, never truncate an inode shared by hard links.
	tmp := filepath.Join(filepath.Dir(path), ".skyra-"+rand.Text())
	f, err := s.root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return "", err
	}
	defer s.root.Remove(tmp)
	if err = f.Chmod(info.Mode().Perm()); err != nil {
		f.Close()
		return "", err
	}
	if err = store(f, before[:i]+new+before[i+len(old):]); err != nil {
		return "", err
	}
	current, err := s.root.Lstat(path)
	if err != nil {
		return "", err
	}
	if !os.SameFile(info, current) || info.Size() != current.Size() || !info.ModTime().Equal(current.ModTime()) || info.Mode() != current.Mode() {
		return "", fmt.Errorf("file changed during edit")
	}
	if err = s.root.Rename(tmp, path); err != nil {
		return "", err
	}
	return diff(path, old, new, 1+strings.Count(before[:i], "\n"), false), nil
}

// Show just the supplied spans. An edit grant doesn't grant a read of surrounding lines.
func diff(path, old, new string, line int, created bool) string {
	var b strings.Builder
	if created {
		b.WriteString("--- /dev/null\n")
	} else {
		fmt.Fprintf(&b, "--- %q\n", path)
	}
	fmt.Fprintf(&b, "+++ %q\n@@ line %d @@\n", path, line)
	for i, v := range []string{old, new} {
		for part := range strings.SplitAfterSeq(v, "\n") {
			if part == "" {
				continue
			}
			b.WriteByte("-+"[i])
			b.WriteString(part)
			if !strings.HasSuffix(part, "\n") {
				b.WriteString("\n\\ No trailing newline in span\n")
			}
		}
	}
	return b.String()
}
