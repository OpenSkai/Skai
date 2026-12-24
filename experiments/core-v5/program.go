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

// View is a fixed prefix of an instance's changes.
type View struct {
	Name     string   `json:"name"`
	Program  string   `json:"program"`
	Revision int      `json:"revision"`
	Changes  []Change `json:"changes"`
}

type Change struct {
	Handle string `json:"handle"`
	Value  Raw    `json:"value"`
}

// Program is one row of the register. Rows from a directory have a core. Rows
// from the executable have Run instead, and hold no state.
type Program struct {
	Name       string            `json:"name"`
	Version    int               `json:"version"`
	Operations []string          `json:"operations"`
	Internal   []string          `json:"-"` // operations only a start's result may use
	Needs      map[string]string `json:"-"` // local name to program
	Creates    []string          `json:"-"`

	// LeavesSkai means running this has effects Skai cannot take back or
	// safely repeat, so it can only be started, never called.
	LeavesSkai bool                                       `json:"-"`
	Run        func(op string, args Raw, view []View) any `json:"-"`

	core string
}

// offers reports whether op may be called by the host or another core.
func (p *Program) offers(op string) bool {
	return slices.Contains(p.Operations, op) && !slices.Contains(p.Internal, op)
}

func (p *Program) producer(op string) string {
	return fmt.Sprintf("%s/%s@%d", p.Name, op, p.Version)
}

// self is how a core names its own instance.
const self = "self"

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
		if err == nil && find(programs, p.Name) != nil {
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
	p := new(Program)
	var hidden struct {
		Internal []string
		Needs    map[string]string
		Creates  []string
	}
	if err = json.Unmarshal(raw, p); err == nil {
		err = json.Unmarshal(raw, &hidden)
	}
	if err != nil {
		return nil, err
	}
	if !namePattern.MatchString(p.Name) || p.Version < 1 || len(p.Operations) == 0 || slices.Contains(p.Operations, "") {
		return nil, errors.New("program.json needs a name, a version and operations")
	}
	for local := range hidden.Needs {
		if !namePattern.MatchString(local) || local == self {
			return nil, fmt.Errorf("%q cannot be a local name", local)
		}
	}
	p.Internal, p.Needs, p.Creates = hidden.Internal, hidden.Needs, hidden.Creates
	p.core = filepath.Join(dir, "core.js")
	if _, err = os.Stat(p.core); err != nil {
		return nil, fmt.Errorf("no core.js: %v", err)
	}
	return p, nil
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

// process runs one instance's core. Every event gets exactly one answer, so
// there is never more than one message in flight. It holds nothing the journal
// does not, so it can be stopped or restored at any time between requests.
type process struct {
	cmd     *exec.Cmd
	in      io.WriteCloser
	out     *os.File
	buf     *bufio.Reader
	current bool // the core's state matches the instance
}

type call struct {
	Target string
	Op     string
	Args   Raw
	View   []string
}

// effect has exactly one of Call, Start and Reply.
type effect struct {
	Call  *call
	Ref   string
	Start *call
	Then  string
	Reply Raw
	Flush bool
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
	return &process{cmd: cmd, in: in, out: out, buf: bufio.NewReader(out)}, nil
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

func (p *process) stop() {
	_ = p.cmd.Process.Kill()
	_ = p.in.Close()
	_ = p.out.Close()
	_ = p.cmd.Wait()
}
