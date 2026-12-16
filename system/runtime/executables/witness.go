package executables

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"strings"

	"golang.org/x/sys/unix"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
)

// inspect uses the same rooted, no-follow traversal as Exec. Missing
// ancestors and unexpected file types cannot prove a mutation succeeded.
func (w *Runtime) inspect(x run.Execute) (string, string, error) {
	d, name, err := parent(w.Root, x.Path)
	if err != nil {
		return "", "", err
	}
	defer d.Close()
	fd := int(d.Fd())
	var st unix.Stat_t
	err = unix.Fstatat(fd, name, &st, unix.AT_SYMLINK_NOFOLLOW)
	if errors.Is(err, os.ErrNotExist) {
		return run.Absent, "", nil
	}
	if err != nil {
		return "", "", err
	}
	if st.Mode&unix.S_IFMT == unix.S_IFDIR {
		return run.Directory, "", nil
	}
	data, _, err := read(fd, name, w.MaxBytes)
	if err != nil {
		return "", "", err
	}
	return node.Hash(data), data, nil
}
func (w *Runtime) Current(ctx context.Context, x run.Execute) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	hash, _, err := w.inspect(x)
	return hash, err
}
func (w *Runtime) Prepare(ctx context.Context, x run.Execute) (run.Expectation, error) {
	var e run.Expectation
	if err := ctx.Err(); err != nil {
		return e, err
	}
	before, data, err := w.inspect(x)
	if err != nil {
		return e, err
	}
	e.Before = before
	switch x.Operation {
	case "write", "mkdir":
		if before != run.Absent {
			return e, os.ErrExist
		}
		e.After = node.Hash(x.Value)
		if x.Operation == "mkdir" {
			e.After = run.Directory
		}
	case "edit", "apply":
		if before == run.Absent || before == run.Directory {
			return e, errors.New("expected regular file")
		}
		after := x.Value
		if x.Operation == "edit" {
			var edit Edit
			if json.Unmarshal([]byte(x.Value), &edit) != nil || edit.Old == "" || strings.Index(data, edit.Old) < 0 || strings.Index(data, edit.Old) != strings.LastIndex(data, edit.Old) {
				return e, errors.New("expected one nonempty match")
			}
			after = strings.Replace(data, edit.Old, edit.New, 1)
		}
		e.After = node.Hash(after)
	default:
		return e, errors.New("no file witness")
	}
	return e, nil
}
func (w *Runtime) Success(x run.Execute) (o run.Observation) { o.Outcome.Value = x.Path; return }
