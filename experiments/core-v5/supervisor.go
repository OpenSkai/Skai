package skai

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

type Config struct {
	Project, Journal, Programs string
	Native                     []Program // programs the executable provides
	Out                        io.Writer // replies to the host
	Log                        io.Writer // diagnostics

	CrashAt       int
	LoseUnflushed bool
	WrapJournal   func(File) File // lets tests make writes and syncs fail
}

// Instance is one program's recorded state. Only apply writes to it.
type Instance struct {
	program  string
	with     map[string]string // need to instance, fixed at creation
	changes  []Change
	children []string // local names, oldest first
	seq      int      // of the newest record that touched it
}

// Request is a dispatch, or the delivery of a result. It is remembered once it
// commits. Until then it exists only in this process.
type Request struct {
	digest string
	reply  *Body // nil while running
	seq    int   // of its commit
	owed   int   // replies the host is waiting for
}

// started is outside work whose result has not been taken in yet.
type started struct {
	Start
	key    string // names this start, and is the id of the request delivering it
	owner  string // the instance that asked
	handle string // of the request that asked
	seq    int
	result Raw
}

// Supervisor state is guarded by mu. It is released only while waiting for a
// program, so everything between two waits is one step to other requests.
type Supervisor struct {
	mu       sync.Mutex
	working  sync.WaitGroup
	project  string
	out, log io.Writer
	steps    *Steps
	journal  *Journal
	programs []*Program

	// Recorded, by instance path, request id and start key.
	instances map[string]*Instance
	requests  map[string]*Request
	starts    map[string]*started

	// Belonging to this process.
	mounted   map[string]bool
	processes map[string]*process
	held      map[string]bool
	queue     []*tree
}

// Open recovers the journal, then brings the project copies up to date.
func Open(c Config) (*Supervisor, error) {
	s := &Supervisor{
		out: c.Out, log: c.Log,
		steps:     &Steps{crashAt: c.CrashAt, loseUnflushed: c.LoseUnflushed},
		instances: map[string]*Instance{}, requests: map[string]*Request{}, starts: map[string]*started{},
		mounted: map[string]bool{}, processes: map[string]*process{}, held: map[string]bool{},
	}
	var err error
	if s.programs, err = loadPrograms(c.Programs, c.Native, s.report); err != nil {
		return nil, err
	}
	if err = os.MkdirAll(c.Project, 0o755); err != nil {
		return nil, err
	}
	if s.project, err = realPath(c.Project); err != nil {
		return nil, err
	}
	if c.Journal == "" {
		return nil, errors.New("a journal is required")
	}
	if err = os.MkdirAll(filepath.Dir(c.Journal), 0o700); err != nil {
		return nil, err
	}
	journalDir, err := realPath(filepath.Dir(c.Journal))
	if err != nil {
		return nil, err
	}
	if strings.HasPrefix(journalDir+"/", s.project+"/") {
		return nil, errors.New("the journal must be outside the project")
	}
	j, records, err := openJournal(filepath.Join(journalDir, filepath.Base(c.Journal)), c.WrapJournal, s.steps)
	if err != nil {
		return nil, err
	}
	s.journal, s.steps.journal = j, j
	for _, r := range records {
		if err = s.apply(r); err != nil {
			break
		}
	}
	flushed := j.flushed
	if err == nil {
		err = j.begin()
	}
	for _, name := range s.topLevel() {
		if err == nil {
			err = s.refreshCopy(name)
		}
	}
	if err != nil {
		j.file.Close()
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resume(flushed)
	return s, nil
}

func realPath(path string) (string, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(path)
}

func (s *Supervisor) report(format string, args ...any) {
	fmt.Fprintf(s.log, "skai: "+format+"\n", args...)
}

func (s *Supervisor) topLevel() []string {
	var names []string
	for path := range s.instances {
		if topName(path) == path {
			names = append(names, path)
		}
	}
	slices.Sort(names)
	return names
}

// A path is a top-level name followed by the local names of children.
func topName(path string) string {
	top, _, _ := strings.Cut(path, "/")
	return top
}
func localName(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }
func ownerOf(path string) string   { return path[:max(strings.LastIndexByte(path, '/'), 0)] }

// must stops the supervisor on the spot. After a failed write nothing here is
// trustworthy, and the next start recovers from the journal anyway.
func (s *Supervisor) must(err error) {
	if err != nil {
		s.report("stopping: %v", err)
		os.Exit(1)
	}
}

func (s *Supervisor) record(r Record) {
	r, err := s.journal.append(r)
	s.must(err)
	s.must(s.apply(r))
}

func (s *Supervisor) flush() { s.must(s.journal.flush()) }

// apply is the only place recorded state changes, both live and on recovery.
func (s *Supervisor) apply(r Record) error {
	bad := fmt.Errorf("record %d (%s) does not fit the journal", r.Seq, r.Kind)
	switch r.Kind {
	case kindFlush:
		return nil
	case kindResult:
		st := s.starts[r.Start]
		if st == nil || st.result != nil {
			return bad
		}
		st.result = r.Value
		return nil
	case kindCommit:
	default:
		return bad
	}
	for i, step := range r.Steps {
		inst := s.instances[step.Instance]
		if (inst == nil) != (step.Program != "") {
			return bad
		}
		switch {
		case step.Program != "":
			if owner := ownerOf(step.Instance); owner != "" {
				if s.instances[owner] == nil {
					return bad
				}
				s.instances[owner].children = append(s.instances[owner].children, localName(step.Instance))
			}
			inst = &Instance{program: step.Program, with: step.With}
			s.instances[step.Instance] = inst
		case step.Start != nil:
			// A request may start several things, so its handle is not enough.
			key := fmt.Sprintf("%s#%d", r.Handle, i)
			s.starts[key] = &started{Start: *step.Start, key: key, owner: step.Instance, handle: r.Handle, seq: r.Seq}
		default:
			inst.changes = append(inst.changes, Change{r.Handle, step.Value})
		}
		inst.seq = r.Seq
	}
	if r.ID != "" {
		x := s.requests[r.ID]
		if x == nil {
			x = &Request{digest: r.Digest}
			s.requests[r.ID] = x
		}
		if x.reply != nil || r.Reply == nil {
			return bad
		}
		x.reply, x.seq = r.Reply, r.Seq
		delete(s.starts, r.ID) // if this was a delivery
	}
	return nil
}

// Receive takes one line from the host.
func (s *Supervisor) Receive(line []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, op, args, err := parse(line)
	if id == "" {
		s.report("ignoring a line: %v", err)
		return
	}
	if err == nil && op == "dispatch" {
		s.dispatch(id, args)
		return
	}
	// The rest is about this process's connection, so it is not remembered.
	var value Raw
	needs := 0 // the newest record the answer rests on
	if err == nil {
		switch op {
		case "search":
			value = encode(Object{"programs": s.programs})
		case "flush":
			s.flush()
			value = encode(Object{"status": "flushed"})
		case "mount":
			value, needs, err = s.mount(args)
		case "unmount":
			value, err = s.unmount(args)
		default:
			err = fmt.Errorf("unknown operation %q", op)
		}
	}
	if err != nil {
		s.deny(id, op, err)
		return
	}
	s.reply(id, op, needs <= s.journal.flushed, newBody("supervisor/"+op+"@1", nil, value))
}

func (s *Supervisor) deny(id, op string, err error) {
	s.reply(id, op, false, newBody("supervisor/error@1", nil, denied(err.Error())))
}

func (s *Supervisor) mount(args Raw) (value Raw, needs int, err error) {
	m, err := fields(args, "name", "program", "with")
	if err != nil {
		return nil, 0, err
	}
	name, program := text(m["name"]), find(s.programs, text(m["program"]))
	if !namePattern.MatchString(name) {
		return nil, 0, errors.New("unusable instance name")
	}
	if program == nil {
		return nil, 0, errors.New("no such program")
	}
	var with map[string]string
	if m["with"] != nil && json.Unmarshal(m["with"], &with) != nil {
		return nil, 0, errors.New("with must map names to instances")
	}
	inst := s.instances[name]
	switch {
	case inst == nil:
		if err = s.checkNew(name, program, with); err != nil {
			return nil, 0, err
		}
		s.record(Record{Kind: kindCommit, Steps: []Step{{Instance: name, Program: program.Name, With: with}}})
		inst = s.instances[name]
	case inst.program != program.Name:
		return nil, 0, fmt.Errorf("%q belongs to another program", name)
	case m["with"] != nil && !maps.Equal(with, inst.with):
		return nil, 0, fmt.Errorf("%q is bound to other instances", name)
	}
	s.mounted[name] = true
	status := "ok"
	if _, conflict := s.inspectCopy(name); conflict {
		status = "conflict"
	}
	return encode(Object{"status": "mounted", "revision": len(inst.changes), "copy": status}), inst.seq, nil
}

// checkNew allows bindings only to instances that already exist, so bindings
// cannot form a cycle.
func (s *Supervisor) checkNew(name string, program *Program, with map[string]string) error {
	for other := range s.instances {
		// Their project files would be the same file on macOS.
		if strings.EqualFold(other, name) {
			return fmt.Errorf("the name differs from %q only by case", other)
		}
	}
	for local, want := range program.Needs {
		if inst := s.instances[with[local]]; inst == nil || inst.program != want || ownerOf(with[local]) != "" {
			return fmt.Errorf("%q must be bound to a top-level instance of %q", local, want)
		}
	}
	if len(with) != len(program.Needs) {
		return errors.New("with binds a name the program does not need")
	}
	return nil
}

func (s *Supervisor) unmount(args Raw) (Raw, error) {
	m, err := fields(args, "name")
	if err != nil {
		return nil, err
	}
	name := text(m["name"])
	if !s.mounted[name] {
		return nil, errors.New("not mounted")
	}
	delete(s.mounted, name)
	for path := range s.processes {
		if topName(path) == name && !s.held[path] {
			s.stop(path)
		}
	}
	return encode(Object{"status": "unmounted"}), nil
}

func (s *Supervisor) reply(id, op string, saved bool, body Body) {
	s.send(struct {
		ID    string `json:"id"`
		Op    string `json:"op"`
		Saved bool   `json:"saved"`
		Args  Body   `json:"args"`
	}{id, op, saved, body})
}

func (s *Supervisor) send(message any) {
	s.steps.hit()
	_, err := s.out.Write(append(encode(message), '\n'))
	s.must(err)
	s.steps.hit()
}

type Stats struct {
	Syncs        int   `json:"syncs"`
	FlushedBytes int64 `json:"flushed_bytes"` // the length of the durable journal
	Steps        int   `json:"steps"`
}

// Close finishes work in flight, including started work and its delivery, and
// updates the project copies. The caller must have stopped calling Receive.
func (s *Supervisor) Close() (Stats, error) {
	s.working.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flush()
	for path := range s.processes {
		s.stop(path)
	}
	for _, name := range s.topLevel() {
		s.must(s.refreshCopy(name))
	}
	return Stats{s.journal.syncs, s.journal.synced, s.steps.count}, s.journal.file.Close()
}
