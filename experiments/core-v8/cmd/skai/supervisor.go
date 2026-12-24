package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"unicode/utf8"
)

type Raw = json.RawMessage
type Object map[string]any

// encode leaves Raw values byte for byte as they are, because handles are
// hashes of those bytes. json.Marshal would escape <, > and & inside them.
func encode(v any) []byte {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		panic(err)
	}
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

// Commit is all that one request did. Handles are sent as their content. Their
// names are not sent, so a name cannot disagree with what it names.
type Commit struct {
	Handles []Raw             `json:"handles"`
	Names   map[string]string `json:"names"` // each one's new current handle
	Value   Raw               `json:"value"` // the reply
}

// Handle is one recorded handle.
type Handle struct {
	name  string
	raw   Raw
	value Raw
	parts []string
	seq   int // of the record that holds it
}

func parse(raw Raw) (*Handle, error) {
	var c struct {
		Value Raw      `json:"value"`
		Parts []string `json:"parts"`
	}
	if json.Unmarshal(raw, &c) != nil || c.Value == nil || c.Parts == nil {
		return nil, errors.New("the commit holds something that is not a handle")
	}
	return &Handle{name: fmt.Sprintf("h/%x", sha256.Sum256(raw)), raw: raw, value: c.Value, parts: c.Parts}, nil
}

// App is one mounted application. Everything but its process is recorded.
type App struct {
	app     string
	seq     int // of the record that created it
	root    string
	handles map[string]*Handle
	order   []string          // of handles, parts first
	names   map[string]string // each one's current handle
	process *process
}

// check returns the commit's handles, or why it cannot be recorded.
func (a *App) check(c *Commit) ([]*Handle, error) {
	if c == nil || c.Value == nil {
		return nil, errors.New("the commit has no reply")
	}
	added := map[string]*Handle{}
	find := func(name string) *Handle {
		if h := a.handles[name]; h != nil {
			return h
		}
		return added[name]
	}
	var handles []*Handle
	for _, raw := range c.Handles {
		h, err := parse(raw)
		if err != nil {
			return nil, err
		}
		for _, p := range h.parts {
			if find(p) == nil {
				return nil, fmt.Errorf("the commit has a part %q, which is not recorded", p)
			}
		}
		added[h.name] = h
		handles = append(handles, h)
	}
	for name, to := range c.Names {
		h := find(to)
		if h == nil {
			return nil, fmt.Errorf("the commit moves %q to something not recorded", name)
		}
		now, exists := a.names[name]
		if exists && (len(h.parts) == 0 || h.parts[0] != now) || !exists && len(h.parts) != 0 {
			return nil, fmt.Errorf("the commit moves %q to something that does not follow its current handle", name)
		}
	}
	return handles, nil
}

// apply is the only place recorded state changes, both live and on recovery.
func (a *App) apply(c *Commit, seq int) error {
	handles, err := a.check(c)
	if err != nil {
		return err
	}
	for _, h := range handles {
		if a.handles[h.name] == nil {
			h.seq = seq
			a.handles[h.name] = h
			a.order = append(a.order, h.name)
		}
	}
	for name, to := range c.Names {
		a.names[name] = to
	}
	return nil
}

type answered struct {
	digest string
	value  Raw
}

// Supervisor does one thing at a time, start to finish.
type Supervisor struct {
	dir      string
	steps    *Steps
	journal  *Journal
	apps     map[string]*App
	mounted  map[string]bool
	requests map[string]answered // every recorded act, by id
}

func open(path, dir string, steps *Steps) (*Supervisor, error) {
	if path == "" {
		return nil, errors.New("a journal is required")
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	s := &Supervisor{dir: dir, steps: steps, apps: map[string]*App{}, mounted: map[string]bool{}, requests: map[string]answered{}}
	j, records, err := openJournal(path, steps)
	if err != nil {
		return nil, err
	}
	s.journal, steps.journal = j, j
	for _, r := range records {
		if err := s.apply(r); err != nil {
			return nil, fmt.Errorf("record %d does not fit the journal: %w", r.Seq, err)
		}
	}
	return s, j.begin()
}

func newApp(app string) *App {
	return &App{app: app, handles: map[string]*Handle{}, names: map[string]string{}}
}

func (s *Supervisor) apply(r Record) error {
	a := s.apps[r.Target]
	switch {
	case r.Kind == kindFlush:
	case r.Kind == kindMount && a == nil:
		a = newApp(r.App)
		if err := a.apply(r.Commit, r.Seq); err != nil {
			return err
		}
		a.seq = r.Seq
		for a.root = range r.Names { // the only name it begins with
		}
		s.apps[r.Target] = a
	case r.Kind == kindCommit && a != nil:
		if err := a.apply(r.Commit, r.Seq); err != nil {
			return err
		}
		if r.ID != "" {
			s.requests[r.ID] = answered{r.Digest, r.Value}
		}
	default:
		return errors.New("unexpected " + r.Kind)
	}
	return nil
}

func (s *Supervisor) record(r Record) {
	must(s.journal.append(r))
	r.Seq = s.journal.seq
	must(s.apply(r))
}

var (
	uuidPattern = regexp.MustCompile(`^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`)
	namePattern = regexp.MustCompile(`^[A-Za-z0-9_-][A-Za-z0-9._-]{0,99}$`)
)

// receive answers one line from the host.
func (s *Supervisor) receive(line []byte) {
	var q Object
	err := json.Unmarshal(line, &q)
	id, _ := q["id"].(string)
	if !uuidPattern.MatchString(id) {
		log.Print("ignoring a line with no usable id")
		return
	}
	if err == nil && !utf8.Valid(line) {
		err = errors.New("not UTF-8")
	}
	op, _ := q["op"].(string)
	var value any
	saved := false
	if err == nil {
		value, saved, err = s.answer(id, op, q)
	}
	if err != nil {
		value, saved = Object{"status": "failed", "error": err.Error()}, false
	}
	s.steps.hit()
	_, err = os.Stdout.Write(append(encode(struct {
		ID    string `json:"id"`
		Op    string `json:"op"`
		Saved bool   `json:"saved"`
		Value any    `json:"value"`
	}{id, op, saved, value}), '\n'))
	must(err)
	s.steps.hit()
}

func (s *Supervisor) answer(id, op string, q Object) (value any, saved bool, err error) {
	for key := range q {
		if key != "id" && key != "op" && key != "args" && key != "by" {
			return nil, false, fmt.Errorf("unexpected field %q", key)
		}
	}
	if q["by"] == nil {
		q["by"] = "human"
	}
	if by, _ := q["by"].(string); by == "" {
		return nil, false, errors.New("by must name an actor")
	}
	args, _ := q["args"].(map[string]any)
	if op == "flush" {
		must(s.journal.flush())
		return Object{"status": "flushed"}, true, nil
	}
	if args == nil {
		return nil, false, errors.New("args must be an object")
	}
	if op == "mount" {
		name, _ := args["name"].(string)
		app, _ := args["app"].(string)
		if err := s.mount(name, app); err != nil {
			return nil, false, err
		}
		return Object{"status": "mounted"}, s.apps[name].seq <= s.journal.flushed, nil
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(encode(q)))
	if old, ok := s.requests[id]; ok && op == "act" {
		if old.digest != digest {
			return nil, false, errors.New("this id was used for a different request")
		}
		return old.value, true, nil
	}
	target, _ := args["target"].(string)
	if !s.mounted[target] {
		return nil, false, fmt.Errorf("%q is not mounted", target)
	}
	a := s.apps[target]
	by := q["by"].(string)
	if by == a.root {
		return nil, false, fmt.Errorf("%q is not an actor", by)
	}
	switch op {
	case "read":
		handle, _ := args["handle"].(string)
		h := a.handles[handle]
		if h == nil {
			return nil, false, fmt.Errorf("no handle %q", handle)
		}
		return Object{"handle": handle, "value": h.value, "parts": h.parts}, true, nil
	case "state":
		c, err := s.ask(a, q)
		if err != nil {
			return nil, false, err
		}
		return c.Value, true, nil
	case "frame", "act":
		c, err := s.ask(a, q)
		if err != nil {
			return nil, false, err
		}
		_, err = a.check(c)
		for name := range c.Names {
			if err == nil && name != by && (name != a.root || op == "frame") {
				err = fmt.Errorf("the commit moves %q, which is not %s's", name, by)
			}
		}
		if err == nil && op == "act" && c.Names[by] == "" {
			err = fmt.Errorf("the commit does not add to %s's work", by)
		}
		if err != nil {
			a.stop() // it may believe what was not recorded
			return nil, false, err
		}
		if op == "act" {
			s.record(Record{Kind: kindCommit, Target: target, ID: id, Digest: digest, Commit: c})
			must(s.journal.flush())
			return c.Value, true, nil
		}
		if len(c.Handles) > 0 {
			s.record(Record{Kind: kindCommit, Target: target, Commit: c})
		}
		var frame struct{ Handle string }
		err = json.Unmarshal(c.Value, &frame)
		h := a.handles[frame.Handle]
		return c.Value, h != nil && h.seq <= s.journal.flushed, err
	}
	return nil, false, fmt.Errorf("unknown operation %q", op)
}

// mount starts the application before recording it, so that a name is never
// given to one that does not load.
func (s *Supervisor) mount(name, app string) error {
	if !namePattern.MatchString(name) || !namePattern.MatchString(app) {
		return errors.New("mount needs a name and an app")
	}
	a := s.apps[name]
	if a != nil && a.app != app {
		return fmt.Errorf("%q belongs to %q", name, a.app)
	}
	fresh := a == nil
	if fresh {
		a = newApp(app)
	}
	begun, err := s.start(a)
	if err != nil {
		return err
	}
	if fresh {
		if _, err := a.check(begun); err != nil {
			a.stop()
			return err
		}
		s.record(Record{Kind: kindMount, Target: name, App: app, Commit: begun})
		s.apps[name].process = a.process
	}
	s.mounted[name] = true
	return nil
}
