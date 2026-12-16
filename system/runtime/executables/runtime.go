// Package executables dispatches only kernel-authorized requests.
package executables

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/sys/unix"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/runtime/conversion"
)

type Provider interface {
	Exec(context.Context, run.Execute) (run.Observation, error)
}

// Reviews looks up a trusted decision and recomputes the current staged inputs.
type Reviews interface {
	Lookup(context.Context, string) (conversion.Review, conversion.Candidate, error)
}
type Runtime struct {
	Root     *os.File
	Model    Provider
	Reviews  Reviews
	MaxBytes int
}
type Edit struct{ Old, New string }
type Spec struct {
	Name, Usage string
	Mutates     bool
	Rights      []string `json:",omitempty"`
}

var catalog = []Spec{
	{"head", "First ten lines", false, nil}, {"tail", "Last ten lines", false, nil}, {"grep", "Select lines matching a Go regular expression", false, nil},
	{"wc", "Line, word and byte counts", false, nil}, {"stat", "Mode, size and modification time", false, nil}, {"file", "Detect media type", false, nil},
	{"du", "Logical bytes of a regular file", false, nil}, {"pwd", "Current directory", false, nil}, {"cd", "Enter a directory beneath a descriptor held with read or list", false, nil},
	{"read", "Read a regular file", false, nil}, {"cat", "Read a regular file", false, nil}, {"ls", "List a directory", false, nil},
	{"mkdir", "Create a directory", true, nil}, {"write", "Create a new file", true, nil}, {"edit", "Replace one unique match using JSON Old and New", true, nil},
	{"tree", "Read the project manifest", false, nil}, {"apply", "Install an approved verified candidate", true, nil},
	{"model", "Submit a conversation delta", false, nil}, {"help", "List operation specifications", false, nil},
	{"open", "Derive a descriptor beneath fd with a subset of its rights", false, nil},
}

// Catalog describes each operation with the descriptor rights the kernel
// checks for it. Discovery grants no authority.
func Catalog() []Spec {
	specs := append([]Spec(nil), catalog...)
	for i := range specs {
		op, _ := capabilities.Lookup(specs[i].Name)
		specs[i].Rights = op.Rights
	}
	return specs
}

func (w *Runtime) Exec(ctx context.Context, x run.Execute) (run.Observation, error) {
	var o run.Observation
	if err := ctx.Err(); err != nil {
		return o, err
	}
	if x.Operation == "model" {
		if w.Model == nil {
			return o, errors.New("no provider")
		}
		return w.Model.Exec(ctx, x)
	}
	if x.Operation == "help" {
		b, _ := json.Marshal(Catalog())
		o.Outcome.Value = string(b)
		return o, nil
	}
	if w.Root == nil || w.MaxBytes <= 0 || len(x.Value) > w.MaxBytes {
		return o, errors.New("invalid workspace or request size")
	}
	dir, name, err := parent(w.Root, x.Path)
	if err != nil {
		return o, err
	}
	defer dir.Close()
	fd := int(dir.Fd())
	switch x.Operation {
	case "stat", "du":
		o.Outcome.Value, err = metadata(fd, name, x.Operation)
		return o, err
	case "cd":
		f, e := open(fd, name, unix.O_DIRECTORY)
		if e != nil {
			return o, e
		}
		f.Close()
		o.Outcome.Value = x.Path
		return o, nil
	case "mkdir":
		err = unix.Mkdirat(fd, name, 0755)
	case "write":
		// Publish a fully synced file without replacing an existing path.
		tmp := ".skyra-" + rand.Text()
		if err = create(fd, tmp, x.Value, 0644); err == nil {
			defer unix.Unlinkat(fd, tmp, 0)
			err = unix.Linkat(fd, tmp, fd, name, 0)
		}
	case "ls":
		f, e := open(fd, name, unix.O_DIRECTORY)
		if e != nil {
			return o, e
		}
		defer f.Close()
		entries, e := f.Readdirnames(-1)
		if e != nil {
			return o, e
		}
		sort.Strings(entries)
		o.Outcome.Value = strings.Join(entries, "\n")
	case "tree", "read", "cat", "edit", "apply", "head", "tail", "grep", "wc", "file":
		if x.Operation == "tree" && x.Path != ".skyra/project.json" {
			return o, errors.New("invalid manifest descriptor")
		}
		data, mode, e := read(fd, name, w.MaxBytes)
		if e != nil {
			return o, e
		}
		switch x.Operation {
		case "edit":
			var change Edit
			if json.Unmarshal([]byte(x.Value), &change) != nil || change.Old == "" || strings.Index(data, change.Old) < 0 || strings.Index(data, change.Old) != strings.LastIndex(data, change.Old) {
				return o, errors.New("expected one nonempty match")
			}
			updated := strings.Replace(data, change.Old, change.New, 1)
			if len(updated) > w.MaxBytes {
				return o, errors.New("edited file too large")
			}
			err = replace(fd, name, updated, mode)
		case "apply":
			if w.Reviews == nil {
				return o, errors.New("missing review service")
			}
			review, current, e := w.Reviews.Lookup(ctx, x.Path)
			if e != nil {
				return o, e
			}
			current.Path = x.Path
			current.Original = node.Hash(data)
			current.Candidate = node.Hash(x.Value)
			if e = review.Check(current); e != nil {
				return o, e
			}
			err = replace(fd, name, x.Value, mode)
		default:
			o.FullFile = x.Operation == "read" || x.Operation == "cat"
			o.Outcome.Value, err = project(x.Operation, data, x.Value)
			return o, err
		}
	default:
		return o, fmt.Errorf("unknown executable %q", x.Operation)
	}
	if err != nil {
		return o, err
	}
	if x.Operation != "ls" {
		err = dir.Sync()
		o.Outcome.Value = x.Path
	}
	return o, err
}

// Walk each directory by descriptor so even an in-workspace symlink cannot
// redirect an exact-path grant.
func parent(root *os.File, path string) (*os.File, string, error) {
	if !fs.ValidPath(path) {
		return nil, "", errors.New("invalid path")
	}
	parts := strings.Split(path, "/")
	dir, err := open(int(root.Fd()), ".", unix.O_DIRECTORY)
	if err != nil {
		return nil, "", err
	}
	for _, part := range parts[:len(parts)-1] {
		next, e := open(int(dir.Fd()), part, unix.O_DIRECTORY)
		dir.Close()
		if e != nil {
			return nil, "", e
		}
		dir = next
	}
	return dir, parts[len(parts)-1], nil
}
func open(dir int, name string, flags int) (*os.File, error) {
	fd, err := unix.Openat(dir, name, unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK|flags, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}
func read(dir int, name string, maxBytes int) (string, uint32, error) {
	f, err := open(dir, name, unix.O_RDONLY)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		return "", 0, errors.New("expected regular file")
	}
	b, err := io.ReadAll(io.LimitReader(f, int64(maxBytes)+1))
	if err != nil {
		return "", 0, err
	}
	if len(b) > maxBytes || !utf8.Valid(b) {
		return "", 0, errors.New("expected bounded UTF-8 text")
	}
	return string(b), uint32(st.Mode().Perm()), nil
}
func create(dir int, name, data string, mode uint32) error {
	fd, err := unix.Openat(dir, name, unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC|unix.O_WRONLY, mode)
	if err != nil {
		return err
	}
	f := os.NewFile(uintptr(fd), name)
	if _, err = f.WriteString(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	return errors.Join(err, closeErr)
}
func replace(dir int, name, data string, mode uint32) error {
	tmp := ".skyra-" + rand.Text()
	if err := create(dir, tmp, data, mode); err != nil {
		return err
	}
	defer unix.Unlinkat(dir, tmp, 0)
	return unix.Renameat(dir, tmp, dir, name)
}
