// Package boot connects trusted host configuration to one system journal.
package boot

import (
	"context"
	"encoding/json"
	"errors"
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
	root      *os.File
	authority capabilities.Authority
}

func (w *Worker) Close() error { return errors.Join(w.log.Close(), w.root.Close()) }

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
	w := &Worker{Shell: &shell.Shell{Program: p, Runtime: rt, Journal: log, Host: c.Host}, root: root, log: log, authority: c.Authority}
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
