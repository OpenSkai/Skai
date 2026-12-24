package skai

import (
	"errors"
	"fmt"
	"io"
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

type Change struct {
	Handle string `json:"handle"`
	Value  Raw    `json:"value"`
	seq    int
}

// Instance is one program's state. name, program, changes and last come from
// the journal. The rest belongs to this process.
type Instance struct {
	name    string
	program string
	changes []Change
	last    int // seq of its newest record

	mounted *Program // nil when not mounted
	queue   []job
	busy    bool
	process *process
}

// Request is everything the journal knows about one id, plus who is waiting.
type Request struct {
	id, op string
	args   Raw
	handle string
	seq    int

	viewed     *Instance // the view fixed when the request arrived
	viewedAt   int
	revision   int      // of the change it recorded, or 0
	calls      []string // sent outside Skai, in order
	answers    []Raw    // for the first len(answers) calls
	reply      *Body
	replyNeeds int // the reply is saved once this seq is flushed

	started bool // by this process
	asked   int  // outside calls made by this process's attempt
	owed    int  // replies the host is waiting for
}

// job is a dispatch that has been resolved to a mounted instance.
type job struct {
	request  *Request
	instance *Instance
	program  *Program
	op       string
	args     Raw
}

// Supervisor state is guarded by mu. It is released only while waiting for a
// program, so everything between two waits is one step to other instances.
type Supervisor struct {
	mu       sync.Mutex
	working  sync.WaitGroup
	project  string
	out, log io.Writer
	steps    *Steps
	journal  *Journal

	programs  []*Program
	instances map[string]*Instance
	requests  map[string]*Request
}

// Open recovers the journal, then brings the project copies up to date.
func Open(c Config) (*Supervisor, error) {
	s := &Supervisor{
		out: c.Out, log: c.Log,
		steps:     &Steps{crashAt: c.CrashAt, loseUnflushed: c.LoseUnflushed},
		instances: map[string]*Instance{}, requests: map[string]*Request{},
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
	if err == nil {
		err = j.begin()
	}
	for _, inst := range s.sorted() {
		if err == nil {
			err = s.refreshCopy(inst)
		}
	}
	if err != nil {
		j.file.Close()
		return nil, err
	}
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

func (s *Supervisor) sorted() []*Instance {
	var all []*Instance
	for _, inst := range s.instances {
		all = append(all, inst)
	}
	slices.SortFunc(all, func(a, b *Instance) int { return strings.Compare(a.name, b.name) })
	return all
}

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
	x, inst := s.requests[r.ID], s.instances[r.Instance]
	bad := func() error { return fmt.Errorf("record %d (%s) does not fit the journal", r.Seq, r.Kind) }
	switch r.Kind {
	case kindFlush:
		return nil
	case kindInstance:
		if inst != nil {
			return bad()
		}
		s.instances[r.Instance] = &Instance{name: r.Instance, program: r.Program, last: r.Seq}
		return nil
	case kindRequest:
		if x != nil || r.Instance != "" && (inst == nil || r.Revision > len(inst.changes)) {
			return bad()
		}
		s.requests[r.ID] = &Request{id: r.ID, op: r.Op, args: r.Args, handle: r.Handle, seq: r.Seq, viewed: inst, viewedAt: r.Revision}
		return nil
	}
	if x == nil || x.reply != nil {
		return bad()
	}
	switch r.Kind {
	case kindChange:
		if inst == nil || x.revision != 0 || r.Revision != len(inst.changes)+1 {
			return bad()
		}
		inst.changes = append(inst.changes, Change{x.handle, r.Value, r.Seq})
		inst.last, x.revision = r.Seq, r.Revision
	case kindCall:
		x.calls = append(x.calls, string(r.Args))
	case kindAnswer:
		if len(x.answers) >= len(x.calls) {
			return bad()
		}
		x.answers = append(x.answers, r.Value)
	case kindReply:
		if r.Reply == nil {
			return bad()
		}
		x.reply = r.Reply
	default:
		return bad()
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
	x := s.requests[id]
	if err == nil && x != nil && (x.op != op || !same(x.args, args)) {
		err = errors.New("this id was used for a different request")
	}
	if err != nil {
		// Not recorded: the id may belong to another request.
		s.send(id, op, false, newBody("supervisor/error@1", nil, denied(err.Error())))
		return
	}
	if x == nil {
		s.start(s.admit(id, op, args), false)
		return
	}
	switch {
	case x.reply != nil:
		s.remount(x)
		s.answer(x)
	case x.started:
		x.owed++
	case x.revision > 0:
		x.owed++
		s.finish(x, "supervisor/recover@1", []string{x.handle}, 0, encode(Object{"status": "accepted", "revision": x.revision}))
	case len(x.calls) > len(x.answers):
		x.owed++
		s.finish(x, "supervisor/recover@1", []string{x.handle}, 0, interrupted)
	default:
		s.start(x, true)
	}
}

var interrupted = encode(Object{"status": "interrupted"})

// admit records a new request. A view is fixed here, in the same record, so
// running the request again after a restart sees what it saw the first time.
func (s *Supervisor) admit(id, op string, args Raw) *Request {
	r := Record{Kind: kindRequest, ID: id, Op: op, Args: args, Handle: newHandle()}
	if op == "dispatch" {
		if j, err := s.route(args); err == nil && j.program.Run != nil {
			if inst := s.instances[text(member(j.args, "view"))]; inst != nil && inst.mounted != nil {
				r.Instance, r.Revision = inst.name, len(inst.changes)
			}
		}
	}
	s.record(r)
	return s.requests[id]
}

// route resolves a dispatch. Naming the instance is always explicit.
func (s *Supervisor) route(args Raw) (job, error) {
	m, err := fields(args, "target", "op", "args")
	if err != nil {
		return job{}, err
	}
	inst := s.instances[text(m["target"])]
	if inst == nil || inst.mounted == nil {
		return job{}, errors.New("no such target")
	}
	j := job{instance: inst, program: inst.mounted, op: text(m["op"]), args: m["args"]}
	if j.args == nil {
		j.args = Raw("null")
	}
	if !slices.Contains(j.program.Operations, j.op) {
		return job{}, errors.New("unknown operation")
	}
	return j, nil
}

// start runs a request. Again means an earlier process started it and left
// nothing behind that must not be repeated.
func (s *Supervisor) start(x *Request, again bool) {
	x.started = true
	x.owed++
	var value Raw
	var err error
	needs := x.seq
	switch x.op {
	case "search":
		value = encode(Object{"programs": s.programs})
	case "flush":
		s.flush()
		value = encode(Object{"status": "flushed"})
	case "mount":
		var inst *Instance
		if inst, err = s.mount(x.args); err == nil {
			needs = max(needs, inst.last)
			status := "ok"
			if _, conflict := s.inspectCopy(inst); conflict {
				status = "conflict"
			}
			value = encode(Object{"status": "mounted", "revision": len(inst.changes), "copy": status})
		}
	case "unmount":
		err = s.unmount(x.args, again)
		value = encode(Object{"status": "unmounted"})
	case "dispatch":
		var j job
		if j, err = s.route(x.args); err == nil && j.program.Run != nil && member(j.args, "view") != nil && x.viewed == nil {
			err = errors.New("the view is not mounted")
		}
		if err == nil {
			j.request = x
			s.enqueue(j)
			return
		}
	default:
		err = fmt.Errorf("unknown operation %q", x.op)
	}
	producer := "supervisor/" + x.op + "@1"
	if err != nil {
		producer, value = "supervisor/error@1", denied(err.Error())
	}
	s.finish(x, producer, []string{x.handle}, needs, value)
}

func (s *Supervisor) mount(args Raw) (*Instance, error) {
	m, err := fields(args, "name", "program")
	if err != nil {
		return nil, err
	}
	name, program := text(m["name"]), find(s.programs, text(m["program"]))
	if !namePattern.MatchString(name) {
		return nil, errors.New("unusable instance name")
	}
	if program == nil {
		return nil, errors.New("no such program")
	}
	inst := s.instances[name]
	if inst == nil {
		for other := range s.instances {
			// Their project files would be the same file on macOS.
			if strings.EqualFold(other, name) {
				return nil, fmt.Errorf("the name differs from %q only by case", other)
			}
		}
		s.record(Record{Kind: kindInstance, Instance: name, Program: program.Name})
		inst = s.instances[name]
	}
	if inst.program != program.Name {
		return nil, fmt.Errorf("%q belongs to another program", name)
	}
	inst.mounted = program
	return inst, nil
}

// remount handles a retried mount from before a restart. The original answer
// is replayed, but mounts do not outlive a process, so the answer would be
// untrue unless the mount is made again.
func (s *Supervisor) remount(x *Request) {
	if x.started || x.op != "mount" {
		return
	}
	x.started = true
	if text(member(x.reply.Value, "status")) == "mounted" {
		if _, err := s.mount(x.args); err != nil {
			s.report("could not mount again: %v", err)
		}
	}
}

func (s *Supervisor) unmount(args Raw, again bool) error {
	m, err := fields(args, "name")
	if err != nil {
		return err
	}
	inst := s.instances[text(m["name"])]
	if inst == nil || inst.mounted == nil {
		if again {
			return nil // the restart already unmounted it
		}
		return errors.New("not mounted")
	}
	inst.mounted = nil
	if !inst.busy {
		inst.stop()
	}
	return nil
}

// finish ends a request with its one answer.
func (s *Supervisor) finish(x *Request, producer string, dependencies []string, needs int, value Raw) {
	body := newBody(producer, dependencies, value)
	s.record(Record{Kind: kindReply, ID: x.id, Reply: &body})
	if len(x.calls) > 0 {
		// Work that left Skai cannot be run again, so its reply must last.
		s.flush()
	}
	x.replyNeeds = needs
	for ; x.owed > 0; x.owed-- {
		s.answer(x)
	}
}

func (s *Supervisor) answer(x *Request) {
	s.send(x.id, x.op, x.replyNeeds <= s.journal.flushed, *x.reply)
}

func (s *Supervisor) send(id, op string, saved bool, body Body) {
	line := encode(struct {
		ID    string `json:"id"`
		Op    string `json:"op"`
		Saved bool   `json:"saved"`
		Args  Body   `json:"args"`
	}{id, op, saved, body})
	s.steps.hit()
	_, err := s.out.Write(append(line, '\n'))
	s.must(err)
	s.steps.hit()
}

type Stats struct {
	Syncs        int   `json:"syncs"`
	FlushedBytes int64 `json:"flushed_bytes"`
	Steps        int   `json:"steps"`
}

// Close finishes work in flight and updates the project copies. The caller
// must have stopped calling Receive.
func (s *Supervisor) Close() (Stats, error) {
	s.working.Wait()
	s.mu.Lock()
	defer s.mu.Unlock()
	s.flush()
	for _, inst := range s.sorted() {
		inst.stop()
		s.must(s.refreshCopy(inst))
	}
	return Stats{s.journal.syncs, s.journal.synced, s.steps.count}, s.journal.file.Close()
}
