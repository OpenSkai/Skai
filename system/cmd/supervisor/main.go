// skyra-supervisor owns one Think channel. Commands run serially so a worker
// can only be replaced between completed turns.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"skyra/system/host/lease"
)

type command struct {
	Protocol                int
	Op, Session, Mode, Path string
	Resume                  bool
}
type info struct {
	Kind     string `json:"kind"`
	Text     string `json:"text"`
	Protocol int    `json:"protocol"`
	Version  string `json:"version"`
	Build    string `json:"build"`
	Previous string `json:"previous,omitempty"`
}
type binary struct {
	path, build, version string
}
type worker struct {
	binary
	cmd    *exec.Cmd
	input  io.WriteCloser
	output *bufio.Reader
	cancel context.CancelFunc
	state  string
}

func (w *worker) stop() {
	w.input.Close()
	w.cancel()
	w.cmd.Wait()
}

// Snapshot the selected executable. Rebuilding at the same path cannot
// mutate either the running binary or the rollback target.
func stage(dir, path string) (binary, error) {
	var b binary
	if !filepath.IsAbs(path) {
		return b, errors.New("choose an absolute runtime path")
	}
	stat, err := os.Stat(path)
	if err != nil {
		return b, err
	}
	if !stat.Mode().IsRegular() || stat.Mode().Perm()&0111 == 0 {
		return b, errors.New("choose an executable file")
	}
	src, err := os.Open(path)
	if err != nil {
		return b, err
	}
	defer src.Close()
	dst, err := os.CreateTemp(dir, "runtime-")
	if err != nil {
		return b, err
	}
	defer os.Remove(dst.Name())
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(dst, h), src)
	if err == nil {
		err = dst.Chmod(0500)
	}
	if e := dst.Close(); err == nil {
		err = e
	}
	if err != nil {
		return b, err
	}
	b.build = fmt.Sprintf("%x", h.Sum(nil))
	b.path = filepath.Join(dir, b.build)
	if _, err = os.Stat(b.path); os.IsNotExist(err) {
		err = os.Rename(dst.Name(), b.path)
	}
	return b, err
}

type supervisor struct {
	ctx      context.Context
	out      *json.Encoder
	dir      string
	lock     *os.File
	resume   json.RawMessage
	active   *worker
	previous binary
}

func (s *supervisor) report(kind, text string) error {
	return s.out.Encode(info{kind, text, protocol.Version, s.active.version, s.active.build, s.previous.version})
}

func (s *supervisor) start(b binary, restore bool) (*worker, error) {
	ctx, cancel := context.WithCancel(s.ctx)
	cmd := exec.CommandContext(ctx, b.path, "--supervised")
	cmd.ExtraFiles = []*os.File{s.lock}
	cmd.Stderr = os.Stderr
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = 2 * time.Second
	in, err := cmd.StdinPipe()
	if err != nil {
		cancel()
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()
		in.Close()
		return nil, err
	}
	if err = cmd.Start(); err != nil {
		cancel()
		return nil, err
	}
	w := &worker{binary: b, cmd: cmd, input: in, output: bufio.NewReader(out), cancel: cancel}
	// A candidate must greet us before it sees any conversation data.
	timer := time.AfterFunc(10*time.Second, cancel)
	var hello protocol.Hello
	line, err := w.output.ReadBytes('\n')
	if err != nil || json.Unmarshal(line, &hello) != nil || hello.Protocol != protocol.Version || strings.TrimSpace(hello.Version) == "" {
		err = errors.New("incompatible runtime handshake")
	} else {
		w.version = hello.Version
		if restore {
			timer.Reset(60 * time.Second)
			err = w.exchange(s.resume, "ready", nil)
			if err == nil && w.state != s.active.state {
				err = errors.New("restored conversation state differs")
			}
		}
	}
	if !timer.Stop() || ctx.Err() != nil {
		err = errors.New("runtime startup timed out or was interrupted")
	}
	if err != nil {
		w.stop()
		return nil, err
	}
	return w, nil
}

// During a handoff, replay events go only to this verifier. Studio keeps
// its existing messages, pins and draft.
func (w *worker) exchange(raw json.RawMessage, finish string, out *json.Encoder) error {
	if err := json.NewEncoder(w.input).Encode(raw); err != nil {
		return err
	}
	for {
		line, err := w.output.ReadBytes('\n')
		if err != nil {
			return fmt.Errorf("runtime stopped before %s: %w", finish, err)
		}
		var e struct{ Kind, Text, State, Type string }
		if err = json.Unmarshal(line, &e); err != nil {
			return err
		}
		if e.Kind == "error" {
			return errors.New(e.Text)
		}
		done := e.Kind == finish || (finish == "ready" && e.Kind == "recovery" && out != nil)
		if done {
			if len(e.State) != 64 {
				return errors.New("missing runtime checkpoint")
			}
			w.state = e.State
		}
		if out != nil {
			if err = out.Encode(json.RawMessage(line)); err != nil {
				return err
			}
		}
		if done {
			return nil
		}
	}
}

func (s *supervisor) replace(c command) error {
	b := s.previous
	var err error
	if c.Op == "switch" {
		b, err = stage(s.dir, c.Path)
	}
	if err == nil && b.path == "" {
		err = errors.New("no previous runtime")
	}
	if err == nil && b.build == s.active.build {
		err = errors.New("that build is already running")
	}
	var candidate *worker
	if err == nil {
		candidate, err = s.start(b, true)
	}
	if err != nil {
		if b.path != "" && b.path != s.active.path && b.path != s.previous.path {
			os.Remove(b.path)
		}
		return s.report("switch_failed", err.Error())
	}
	old := s.active
	if s.previous.path != "" && s.previous.path != candidate.path {
		os.Remove(s.previous.path)
	}
	s.active = candidate
	s.previous = old.binary
	old.stop()
	return s.report("switched", "")
}

func serve(ctx context.Context, in io.Reader, out io.Writer, bin string) error {
	d := json.NewDecoder(in)
	s := supervisor{ctx: ctx, out: json.NewEncoder(out)}
	for {
		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			if err == io.EOF {
				return nil
			}
			return err
		}
		var c command
		if err := json.Unmarshal(raw, &c); err != nil {
			return err
		}
		if c.Protocol != protocol.Version {
			return errors.New("unsupported Studio protocol")
		}
		if s.active == nil {
			if c.Op != "open" || c.Mode != "think" {
				return errors.New("open a Think session first")
			}
			base, err := protocol.Base()
			if err != nil {
				return err
			}
			s.lock, err = protocol.Acquire(base, c.Session, nil)
			if err != nil {
				return err
			}
			defer s.lock.Close()
			s.dir, err = os.MkdirTemp("", "skyra-runtime-")
			if err != nil {
				return err
			}
			defer os.RemoveAll(s.dir)
			b, err := stage(s.dir, filepath.Join(bin, "skyra-node"))
			if err != nil {
				return err
			}
			s.active, err = s.start(b, false)
			if err != nil {
				return err
			}
			defer func() { s.active.stop() }()
			var init map[string]json.RawMessage
			if err = json.Unmarshal(raw, &init); err != nil {
				return err
			}
			init["resume"] = json.RawMessage("true")
			delete(init, "text")
			delete(init, "focus")
			delete(init, "recover")
			s.resume, err = json.Marshal(init)
			if err != nil {
				return err
			}
			if err = s.report("runtime", ""); err != nil {
				return err
			}
			finish := "reply"
			if c.Resume {
				init["recover"] = json.RawMessage("true")
				raw, err = json.Marshal(init)
				if err != nil {
					return err
				}
				finish = "ready"
			}
			if err = s.active.exchange(raw, finish, s.out); err != nil {
				return err
			}
			continue
		}
		switch c.Op {
		case "resolve":
			if err := s.active.exchange(raw, "ready", s.out); err != nil {
				return err
			}
		case "turn":
			if err := s.active.exchange(raw, "reply", s.out); err != nil {
				return err
			}
		case "handle", "context":
			finish := map[string]string{"handle": "handle", "context": "window"}[c.Op]
			if err := s.active.exchange(raw, finish, s.out); err != nil {
				return err
			}
		case "switch", "rollback":
			if err := s.replace(c); err != nil {
				return err
			}
		default:
			return errors.New("unknown supervisor command")
		}
	}
}

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	go func() { <-ctx.Done(); os.Stdin.Close() }()
	self, err := os.Executable()
	if err == nil {
		err = serve(ctx, os.Stdin, os.Stdout, filepath.Dir(self))
	}
	if err != nil && ctx.Err() == nil {
		json.NewEncoder(os.Stdout).Encode(info{Protocol: protocol.Version, Kind: "error", Text: err.Error()})
	}
}
