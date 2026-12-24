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
	Handles []Raw              `json:"handles"`
	Moves   map[string]*string `json:"moves"` // holder to its current revision
	Value   Raw                `json:"value"` // the reply
}

// Handle is one recorded handle: its content, and the parts of it that this
// half understands.
type Handle struct {
	name         string
	raw          Raw
	producer     string
	dependencies []string
	revision     bool   // of a holder, so its definition has "previous"
	previous     string // empty for a holder's first revision
}

func parse(raw Raw) (*Handle, error) {
	var c struct {
		Definition struct {
			Producer     string   `json:"producer"`
			Dependencies []string `json:"dependencies"`
			Previous     Raw      `json:"previous"` // "null" when null, nil when absent
		} `json:"definition"`
		Value Raw `json:"value"`
	}
	d := &c.Definition
	if json.Unmarshal(raw, &c) != nil || d.Producer == "" || d.Dependencies == nil || c.Value == nil {
		return nil, errors.New("the commit holds something that is not a handle")
	}
	h := &Handle{name: fmt.Sprintf("h/%x", sha256.Sum256(raw)), raw: raw, producer: d.Producer, dependencies: d.Dependencies}
	if d.Previous != nil {
		h.revision = true
		if string(d.Previous) != "null" && (json.Unmarshal(d.Previous, &h.previous) != nil || h.previous == "") {
			return nil, errors.New("the commit holds a revision whose previous is not a handle")
		}
	}
	return h, nil
}

// App is one mounted application. Everything but its process is recorded.
type App struct {
	app     string
	seq     int // of the record that created it
	handles map[string]*Handle
	order   []string          // of handles, dependencies first
	holders map[string]string // each one's current revision, if it has one
	process *process
}

// back reports whether to is where undo takes this holder. No new revision can
// look like that: it would have to be its own ancestor.
func (a *App) back(holder string, to *string) bool {
	now := a.handles[a.holders[holder]]
	return now != nil && (to == nil && now.previous == "" || to != nil && *to != "" && *to == now.previous)
}

// check returns the commit's handles, or why it cannot be recorded.
func (a *App) check(c *Commit) ([]*Handle, error) {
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
		for _, d := range h.dependencies {
			if find(d) == nil {
				return nil, fmt.Errorf("the commit depends on %q, which is not recorded", d)
			}
		}
		added[h.name] = h
		handles = append(handles, h)
	}
	current := map[string]bool{}
	for name, to := range c.Moves {
		if a.back(name, to) {
			continue
		}
		if to == nil || find(*to) == nil {
			return nil, fmt.Errorf("the commit moves %q to something not recorded", name)
		}
		if h := find(*to); !h.revision || h.previous != a.holders[name] {
			return nil, fmt.Errorf("the commit moves %q to something that does not follow its current revision", name)
		}
		current[*to] = true
	}
	for _, h := range handles {
		if h.revision && !current[h.name] {
			return nil, errors.New("the commit holds a revision that no holder moves to")
		}
	}
	if c.Value == nil {
		return nil, errors.New("the commit has no reply")
	}
	return handles, nil
}

// apply is the only place recorded state changes, both live and on recovery.
func (a *App) apply(c *Commit) error {
	handles, err := a.check(c)
	if err != nil {
		return err
	}
	for _, h := range handles {
		if a.handles[h.name] == nil {
			a.handles[h.name] = h
			a.order = append(a.order, h.name)
		}
	}
	for name, to := range c.Moves {
		if to == nil {
			delete(a.holders, name)
		} else {
			a.holders[name] = *to
		}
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
	requests map[string]answered // every recorded request, by id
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

func (s *Supervisor) apply(r Record) error {
	a := s.apps[r.Target]
	switch {
	case r.Kind == kindFlush:
	case r.Kind == kindMount && a == nil:
		s.apps[r.Target] = &App{app: r.App, seq: r.Seq, handles: map[string]*Handle{}, holders: map[string]string{}}
	case r.Kind == kindCommit && a != nil && r.Commit != nil:
		if err := a.apply(r.Commit); err != nil {
			return err
		}
		s.requests[r.ID] = answered{r.Digest, r.Value}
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
		return nil, false, errors.New("by must name an observer")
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
	if old, ok := s.requests[id]; ok && (op == "dispatch" || op == "hold" || op == "undo") {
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
	switch op {
	case "read":
		handle, _ := args["handle"].(string)
		h := a.handles[handle]
		if h == nil {
			return nil, false, fmt.Errorf("no handle %q", handle)
		}
		var found struct {
			Handle     string `json:"handle"`
			Definition Raw    `json:"definition"`
			Value      Raw    `json:"value"`
		}
		err := json.Unmarshal(h.raw, &found)
		found.Handle = handle
		return found, true, err
	case "state":
		c, err := s.ask(a, q)
		if err != nil {
			return nil, false, err
		}
		return c.Value, true, nil
	case "dispatch", "hold", "undo":
		c, err := s.ask(a, q)
		if err != nil {
			return nil, false, err
		}
		_, err = a.check(c)
		undone := 0
		for name, to := range c.Moves {
			if a.back(name, to) {
				undone++
			}
		}
		if err == nil && (undone > 1 || (undone == 1) != (op == "undo")) {
			err = fmt.Errorf("the commit moves a holder the wrong way for %s", op)
		}
		if err != nil {
			a.stop()
			return nil, false, err
		}
		s.record(Record{Kind: kindCommit, Target: target, ID: id, Digest: digest, Commit: c})
		must(s.journal.flush())
		return c.Value, true, nil
	}
	if project := projections[op]; project != nil {
		value, err := project(a, q["by"].(string), args)
		return value, true, err
	}
	return nil, false, fmt.Errorf("unknown operation %q", op)
}

// projections answer from what is recorded, and record nothing. A file that has
// one adds it here, so removing the file removes only that operation.
var projections = map[string]func(a *App, by string, args Object) (any, error){}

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
		a = &App{app: app, holders: map[string]string{}}
	}
	if err := s.start(a); err != nil {
		return err
	}
	if fresh {
		s.record(Record{Kind: kindMount, Target: name, App: app})
		s.apps[name].process = a.process
	}
	s.mounted[name] = true
	return nil
}
