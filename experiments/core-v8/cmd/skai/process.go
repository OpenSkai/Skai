package main

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
)

//go:embed inside.cjs
var inside string

// process holds nothing the journal does not, so it can be replaced at any
// time. Every message to it gets one answer.
type process struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *os.File
	buf *bufio.Reader
}

// start makes sure the application is running and has what was recorded. It
// returns what a new application begins with.
func (s *Supervisor) start(a *App) (*Commit, error) {
	if a.process != nil {
		return nil, nil
	}
	// Answers use their own pipe, so a core that prints cannot corrupt them.
	out, childOut, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer childOut.Close()
	cmd := exec.Command("node", "-e", inside, "--", filepath.Join(s.dir, a.app), strconv.Itoa(os.Getpid()))
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	cmd.ExtraFiles = []*os.File{childOut}
	in, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		out.Close()
		return nil, err
	}
	a.process = &process{cmd, in, out, bufio.NewReader(out)}
	handles := []Raw{}
	for _, h := range a.order {
		handles = append(handles, a.handles[h].raw)
	}
	begun, err := s.exchange(a, Object{"op": "start", "handles": handles, "names": a.names})
	if err != nil {
		a.stop()
	}
	return begun, err
}

// ask runs one request, first replacing the process if it is gone.
func (s *Supervisor) ask(a *App, request Object) (*Commit, error) {
	if _, err := s.start(a); err != nil {
		return nil, err
	}
	return s.exchange(a, request)
}

func (s *Supervisor) exchange(a *App, message Object) (*Commit, error) {
	s.steps.hit()
	_, err := a.process.in.Write(append(encode(message), '\n'))
	s.steps.hit()
	var line []byte
	if err == nil {
		s.steps.hit()
		line, err = a.process.buf.ReadBytes('\n')
		s.steps.hit()
	}
	if err != nil {
		a.stop()
		return nil, errors.New("the application exited")
	}
	var answer struct {
		Error *string
		Commit
	}
	if err = json.Unmarshal(line, &answer); err != nil {
		a.stop()
		return nil, err
	}
	if answer.Error != nil {
		return nil, errors.New(*answer.Error)
	}
	return &answer.Commit, nil
}

func (a *App) stop() {
	if p := a.process; p != nil {
		_ = p.cmd.Process.Kill()
		_ = p.in.Close()
		_ = p.out.Close()
		_ = p.cmd.Wait()
		a.process = nil
	}
}
