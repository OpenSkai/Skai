// Package boot connects trusted host configuration to one system journal.
package boot

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"skyra/system/image/act"
	"skyra/system/image/think"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/journal"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
	"skyra/system/runtime/executables"
)

type Config struct {
	Workspace, Log string
	Authority      capabilities.Authority
	Provider       executables.Provider
	Host           shell.Endpoint
	Reviews        executables.Reviews
}
type Worker struct {
	*shell.Shell
	log       *journal.File
	path      string
	root      *os.File
	authority capabilities.Authority
}

func (w *Worker) Close() error {
	w.Shell.Machine.Cache.Close()
	return errors.Join(w.Release(), w.root.Close())
}

// Release unlocks the journal between drives, so a supervisor can start a
// replacement worker that replays it. Hold relocks it for one drive.
func (w *Worker) Release() error {
	if w.log == nil {
		return nil
	}
	err := w.log.Close()
	w.log, w.Shell.Journal = nil, nil
	return err
}

func (w *Worker) Hold(fn func() error) error {
	if w.log != nil {
		return fn()
	}
	log, err := journal.Open(w.path)
	if err != nil {
		return err
	}
	w.log, w.Shell.Journal = log, log
	defer w.Release()
	return fn()
}

// Load resolves the system fields of a living tree. Old nodes without an
// image remain descriptive. The first commit pins this snapshot for replay.
func Load(manifest []byte) (node.Program, error) {
	var p node.Program
	err := json.Unmarshal(manifest, &p)
	if err != nil {
		return p, err
	}
	for _, n := range p.Nodes {
		var im node.Image
		switch n.Image {
		case "system/act":
			im = act.Image()
		case "system/think":
			im = think.Image()
		case "system/conversation":
			im = think.Conversation()
		default:
			continue
		}
		if p.Images == nil {
			p.Images = map[string]node.Image{}
		}
		if old, ok := p.Images[n.Image]; ok && old != im {
			return p, errors.New("conflicting built-in image")
		}
		p.Images[n.Image] = im
	}
	return p, nil
}

// ReadAuthority reads a trusted approval file. The file must lie outside
// the workspace it approves.
func ReadAuthority(file string) (capabilities.Authority, error) {
	var a capabilities.Authority
	file, err := filepath.EvalSymlinks(file)
	if err != nil {
		return a, err
	}
	if file, err = filepath.Abs(file); err != nil {
		return a, err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return a, err
	}
	if err = json.Unmarshal(data, &a); err != nil {
		return a, err
	}
	if !Outside(a.Workspace, file) {
		return a, errors.New("host files must be outside workspace")
	}
	return a, nil
}

// ReadProgram loads a reviewed manifest.
func ReadProgram(file string) (node.Program, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return node.Program{}, err
	}
	p, err := Load(data)
	if err == nil && p.Revision == "" {
		err = errors.New("missing program revision")
	}
	return p, err
}

// Outside reports whether path is not the workspace or beneath it.
func Outside(workspace, path string) bool {
	rel, err := filepath.Rel(workspace, path)
	return workspace != "" && err == nil && !filepath.IsLocal(rel)
}

// Approved is the one way a host turns its files into a program and an
// authority. A host that generates a program, such as Studio, writes both
// files with WriteApproved and reads them back through here, exactly as the
// system command reads files a Human reviewed.
func Approved(dir string) (node.Program, capabilities.Authority, error) {
	p, err := ReadProgram(filepath.Join(dir, "program.json"))
	if err != nil {
		return p, capabilities.Authority{}, err
	}
	a, err := ReadAuthority(filepath.Join(dir, "approval.json"))
	if err != nil {
		return p, a, err
	}
	if a.Human.Program != node.Digest(p) {
		return p, a, errors.New("approval does not cover this program")
	}
	return p, a, nil
}

// WriteApproved stores a program and its approval in a private host
// directory outside the workspace. An existing approval is never replaced:
// a different one requires a new directory, so a change needs fresh approval.
func WriteApproved(dir string, p node.Program, a capabilities.Authority) error {
	if !filepath.IsAbs(dir) || !Outside(a.Workspace, dir) {
		return errors.New("approval directory must be outside the workspace")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	for _, f := range []struct {
		name string
		v    any
	}{{"program.json", p}, {"approval.json", a}} {
		data, err := json.MarshalIndent(f.v, "", "  ")
		if err != nil {
			return err
		}
		path := filepath.Join(dir, f.name)
		if old, err := os.ReadFile(path); err == nil {
			if string(old) != string(data) {
				return fmt.Errorf("%s differs from the approved %s; start a new run for fresh approval", f.name, f.name)
			}
			continue
		}
		file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		_, err = file.Write(data)
		if err == nil {
			err = file.Sync()
		}
		if err = errors.Join(err, file.Close()); err != nil {
			return err
		}
	}
	return nil
}

func Open(p node.Program, c Config) (*Worker, error) {
	dir, err := filepath.EvalSymlinks(c.Workspace)
	if err != nil {
		return nil, err
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if dir != c.Authority.Workspace {
		return nil, errors.New("workspace mismatch")
	}
	if !filepath.IsAbs(c.Log) {
		return nil, errors.New("expected absolute journal path")
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(c.Log))
	if err != nil {
		return nil, err
	}
	if rel, e := filepath.Rel(dir, parent); e != nil || filepath.IsLocal(rel) {
		return nil, errors.New("journal must be outside workspace")
	}
	if st, e := os.Lstat(c.Log); e == nil && !st.Mode().IsRegular() {
		return nil, errors.New("expected regular journal")
	}
	root, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	log, err := journal.Open(c.Log)
	if err != nil {
		root.Close()
		return nil, err
	}
	rt := &executables.Runtime{Root: root, MaxBytes: p.Limits.Bytes, Model: c.Provider, Reviews: c.Reviews}
	w := &Worker{Shell: &shell.Shell{Program: p, Machine: run.Machine{Cache: run.NewCache()}, Runtime: rt, Journal: log, Host: c.Host}, root: root, log: log, path: c.Log, authority: c.Authority}
	if err = w.Recover(); err != nil {
		w.Close()
		return nil, err
	}
	rt.MaxBytes = w.Program.Limits.Bytes
	if w.State.ID != "" && node.Digest(w.State.Authority) != node.Digest(c.Authority) {
		w.Close()
		return nil, errors.New("authority changed since start")
	}
	return w, nil
}
func (w *Worker) Start(ctx context.Context, id, input string) error {
	return w.Drive(ctx, &run.Event{Start: &run.Start{ID: id, Input: input, Authority: w.authority}})
}
func (w *Worker) Send(ctx context.Context, endpoint, value string) error {
	return w.Drive(ctx, &run.Event{Message: &run.Message{Endpoint: endpoint, Value: value}})
}
