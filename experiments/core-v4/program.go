package skai

import (
	"bufio"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
)

// View is what a native program may see of an instance: a fixed prefix of its
// changes.
type View struct {
	Revision int
	Handles  []string
	Values   []json.RawMessage
}

// Program is one row of the register. Rows from a directory have a core. Rows
// from the executable have Run instead, and hold no state.
type Program struct {
	Name       string   `json:"name"`
	Version    int      `json:"version"`
	Operations []string `json:"operations"`
	Needs      []string `json:"-"`

	// LeavesSkai means running this has effects Skai cannot take back or
	// safely repeat.
	LeavesSkai bool                                     `json:"-"`
	Run        func(op string, args Raw, view View) any `json:"-"`

	core string
}

func (p *Program) producer(op string) string {
	return fmt.Sprintf("%s/%s@%d", p.Name, op, p.Version)
}

// storage is the target name for the calling instance's own state.
const storage = "storage"

var namePattern = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,99}$`)

// loadPrograms returns the register in a stable order. One unusable directory
// is reported and skipped, so it cannot keep a project from opening.
func loadPrograms(dir string, native []Program, report func(string, ...any)) ([]*Program, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var programs []*Program
	for _, p := range native {
		programs = append(programs, &p)
	}
	for _, e := range entries {
		p, err := loadProgram(filepath.Join(dir, e.Name()))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil && (p.Name == storage || find(programs, p.Name) != nil) {
			err = fmt.Errorf("the name %q is taken", p.Name)
		}
		if err != nil {
			report("skipping program %s: %v", e.Name(), err)
			continue
		}
		programs = append(programs, p)
	}
	return programs, nil
}

func loadProgram(dir string) (*Program, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, os.ErrNotExist
	}
	raw, err := os.ReadFile(filepath.Join(dir, "program.json"))
	if err != nil {
		return nil, err
	}
	var m struct {
		Name       string
		Version    int
		Operations []string
		Needs      []string
	}
	if err = json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if !namePattern.MatchString(m.Name) || m.Version < 1 || len(m.Operations) == 0 || slices.Contains(m.Operations, "") {
		return nil, errors.New("program.json needs a name, a version and operations")
	}
	core := filepath.Join(dir, "core.js")
	if _, err = os.Stat(core); err != nil {
		return nil, fmt.Errorf("no core.js: %v", err)
	}
	return &Program{Name: m.Name, Version: m.Version, Operations: m.Operations, Needs: m.Needs, core: core}, nil
}

func find(programs []*Program, name string) *Program {
	for _, p := range programs {
		if p.Name == name {
			return p
		}
	}
	return nil
}

//go:embed runner.cjs
var runner string

// process is one running core. Every event gets exactly one answer, so there
// is never more than one message in flight.
type process struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *os.File
	buf *bufio.Reader
}

type effect struct {
	ID     string // assigned by the runner, for a call
	Target string
	Op     string
	Args   Raw
	Reply  Raw // set for a reply
}

func startProcess(p *Program) (*process, error) {
	// Answers use their own pipe, so a core that prints cannot corrupt them.
	out, childOut, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer childOut.Close()
	cmd := exec.Command("node", "-e", runner, "--", p.core, strconv.Itoa(os.Getpid()))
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
	return &process{cmd, in, out, bufio.NewReader(out)}, nil
}

func (p *process) send(event any) error {
	_, err := p.in.Write(append(encode(event), '\n'))
	return err
}

func (p *process) receive() ([]effect, error) {
	line, err := p.buf.ReadBytes('\n')
	if err != nil {
		return nil, errors.New("the program exited")
	}
	var m struct {
		Error   *string
		Effects []effect
	}
	if err = json.Unmarshal(line, &m); err != nil {
		return nil, err
	}
	if m.Error != nil {
		return nil, errors.New(*m.Error)
	}
	return m.Effects, nil
}

// stop is abrupt on purpose: a core holds nothing the journal does not.
func (p *process) stop() {
	_ = p.cmd.Process.Kill()
	_ = p.in.Close()
	_ = p.out.Close()
	_ = p.cmd.Wait()
}
