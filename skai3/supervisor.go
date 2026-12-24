package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

//go:embed cores/*.star
var builtIn embed.FS

// Supervisor owns a log. One goroutine does everything here. Only commands run beside it.
type Supervisor struct {
	log      *Log
	file     *File
	entry    Entry // what has happened and is not written yet
	programs Programs
	cores    map[string]*Handle // by name
	grants   map[grant]*Handle
	finished chan finished
	running  int
	out      io.Writer
}

// finished is what came out of a started crossing.
type finished struct {
	n int
	z *Handle
}

// openLog reads a log and takes it over. It runs nothing.
func openLog(path string, steps *Steps) (*Log, *File, error) {
	file, data, err := openFile(path, steps)
	if err != nil {
		return nil, nil, err
	}
	l, kept, err := readLog(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", path, err)
	}
	if kept < len(data) {
		fmt.Fprintf(os.Stderr, "skai3: the last line was not finished: %d bytes moved to %s.cut\n", len(data)-kept, path)
	}
	return l, file, file.begin(path, data[kept:])
}

func readLog(data []byte) (l *Log, kept int, err error) {
	l = newLog()
	kept, err = scan(data, func(e *Entry) error {
		if err := l.know(e); err != nil {
			return err
		}
		for _, c := range e.Crossings {
			if err := l.take(c); err != nil {
				return fmt.Errorf("crossing %d: %w", c.N, err)
			}
		}
		return nil
	})
	return l, kept, err
}

// readCores gives every core's handle by name. Those in dir replace those built in.
func readCores(dir string) (map[string]*Handle, error) {
	cores := map[string]*Handle{}
	add := func(path string, source []byte) (err error) {
		name := strings.TrimSuffix(filepath.Base(path), ".star")
		if cores[name], err = coreHandle(name, string(source)); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		return nil
	}
	files, err := builtIn.ReadDir("cores")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		source, err := builtIn.ReadFile("cores/" + f.Name())
		if err != nil {
			return nil, err
		}
		if err := add(f.Name(), source); err != nil {
			return nil, err
		}
	}
	if dir == "" {
		return cores, nil
	}
	given, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, f := range given {
		if filepath.Ext(f.Name()) != ".star" {
			continue
		}
		path := filepath.Join(dir, f.Name())
		source, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if err := add(path, source); err != nil {
			return nil, err
		}
	}
	return cores, nil
}

func (s *Supervisor) core(name string) *Handle           { return s.cores[name] }
func (s *Supervisor) command(actor, name string) *Handle { return s.grants[grant{actor, name}] }

// serve answers requests until there are no more and every command has ended.
func (s *Supervisor) serve(requests <-chan []byte) error {
	for requests != nil || s.running > 0 {
		var err error
		select {
		case line, ok := <-requests:
			if !ok {
				requests = nil
				continue
			}
			err = s.receive(line)
		case done := <-s.finished:
			s.file.steps.hit()
			s.running--
			s.add(done.z)
			s.record(Crossing{Of: done.n, Z: done.z.Name})
			err = s.advance(done.n)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// receive answers one request. An error of its own is one that ends the process.
func (s *Supervisor) receive(line []byte) error {
	v, err := decode(line)
	if err != nil {
		return s.send(idOf(line), object{"error": clean(err.Error())})
	}
	request, _ := v.(object)
	id := request["id"]
	answer, err := s.do(request)
	if err != nil {
		return s.send(id, object{"error": clean(err.Error())})
	}
	if answer.advance != 0 {
		return s.advance(answer.advance)
	}
	if err := s.commit(); err != nil {
		return err
	}
	return s.send(id, answer.object)
}

// idOf finds the id of a request that has something else in it that cannot be kept exactly.
func idOf(line []byte) any {
	var request struct {
		ID json.RawMessage `json:"id"`
	}
	if json.Unmarshal(line, &request) != nil {
		return nil
	}
	id, err := decode(request.ID)
	if err != nil {
		return nil
	}
	return id
}

// reply is an answer, or else the act that is to be carried on until it has one.
type reply struct {
	object
	advance int
}

// do checks a request before anything is recorded: after an error there is nothing to take back.
func (s *Supervisor) do(request object) (r reply, err error) {
	if request == nil {
		return r, errors.New("a request is an object")
	}
	id, _ := request["id"].(string)
	if length(id) < 1 || length(id) > 200 {
		return r, errors.New("an id is a text of 1 to 200 characters")
	}
	op, _ := request["op"].(string)
	if op == "stats" {
		r.object = s.stats()
		return r, nil
	}
	if op != "look" && op != "act" {
		return r, errors.New("op is look, act or stats")
	}
	by, _ := request["by"].(string)
	if length(by) < 1 || length(by) > 100 {
		return r, errors.New("by is a text of 1 to 100 characters")
	}
	core, _ := request["core"].(string)
	if s.cores[core] == nil && s.log.places[core] == nil {
		return r, fmt.Errorf("there is no core %q", core)
	}
	if op == "look" {
		r.object, err = s.look(by, core, request["state"])
		return r, err
	}
	return s.act(id, by, core, request)
}

func (s *Supervisor) stats() object {
	return object{
		"syncs": num(s.file.syncs), "bytes": num(int(s.file.size)),
		"entries": num(s.log.entries), "crossings": num(len(s.log.crossings)), "open": s.log.open(),
	}
}

func (s *Supervisor) look(by, core string, asked any) (object, error) {
	shown := firstState(core)
	if p := s.log.places[core]; p != nil {
		shown = s.log.handles[p.now().name()]
	}
	if asked != nil {
		name, _ := asked.(string)
		if state, ok := s.log.states[name]; (!ok || state.core != core) && name != shown.Name {
			return nil, fmt.Errorf("that is not a state of %s", core)
		}
		if name != shown.Name {
			shown = s.log.handles[name]
		}
	}
	s.add(shown)
	s.give(look, handle(object{"to": by}, shown.Name), 0)
	return s.log.view(by, s.log.states[shown.Name]), nil
}

func (s *Supervisor) act(id, by, core string, request object) (r reply, err error) {
	made, _ := request["made"].(object)
	parts := []string{}
	if has(made, "value", "parts") {
		var ok bool
		if parts, ok = names(made["parts"]); !ok {
			return r, errors.New("parts is a list of names")
		}
	} else if !has(made, "value") {
		return r, errors.New(`made is {"value", "parts"}`)
	}
	z, err := newHandle(made["value"], parts...)
	if err != nil {
		return r, err
	}
	frame, _ := request["frame"].(string)
	state, ok := s.log.states[frame]
	if !ok || state.core != core {
		return r, fmt.Errorf("the frame is not a state of %s", core)
	}
	f := actor(by)
	if n := s.log.acts[id]; n != 0 {
		before := s.log.at(n)
		if before.F != f.Name || before.X != frame || before.Z != z.Name {
			return r, errors.New("this id was used for another act")
		}
		r.object = s.log.answer(n)
		return r, nil
	}
	if s.log.shown[by][frame] == 0 {
		return r, fmt.Errorf("%s was not shown this frame", by)
	}
	if s.cores[core] == nil {
		return r, fmt.Errorf("there is no core %q to run", core)
	}
	for _, part := range parts {
		if s.log.handles[part] == nil {
			return r, fmt.Errorf("a part is not recorded: %.80q", part)
		}
	}
	s.add(nothing, f, z)
	r.advance = s.record(Crossing{F: f.Name, X: frame, Z: z.Name, ID: id})
	return r, nil
}

// advance carries an action on from crossing n, until it has ended or has to wait for a command.
func (s *Supervisor) advance(n int) error {
	for {
		f, x, err := s.log.next(n, s)
		if err != nil {
			return err
		}
		if f == nil {
			if err := s.commit(); err != nil {
				return err
			}
			act := s.log.act(n)
			return s.send(s.log.at(act).ID, s.log.answer(act))
		}
		switch kind(f) {
		case "command":
			s.add(f, x)
			n = s.record(Crossing{F: f.Name, X: x.Name, After: n})
			if err := s.commit(); err != nil {
				return err
			}
			s.file.steps.hit()
			s.running++
			go func() { s.finished <- finished{n, runCommand(f, x)} }()
			return nil
		case "authority":
			z := s.log.refusal(n, x)
			s.add(f, x, z)
			n = s.record(Crossing{F: f.Name, X: x.Name, Z: z.Name, After: n})
		default:
			n = s.give(f, x, n)
		}
	}
}

// give runs a function that repeats itself, and records it.
func (s *Supervisor) give(f, x *Handle, after int) int {
	made, err := s.log.run(f, x, &s.programs)
	if err != nil {
		panic(err) // the supervisor gave its own operation something it does not take
	}
	s.add(f, x)
	s.add(made...)
	return s.record(Crossing{F: f.Name, X: x.Name, Z: made[len(made)-1].Name, After: after})
}

// add records handles that were not recorded before.
func (s *Supervisor) add(handles ...*Handle) {
	for _, h := range handles {
		if s.log.handles[h.Name] == nil {
			s.log.handles[h.Name] = h
			s.entry.Handles = append(s.entry.Handles, h)
		}
	}
}

func (s *Supervisor) record(c Crossing) int {
	c.N = len(s.log.crossings) + 1
	if err := s.log.take(c); err != nil {
		panic(err) // it was just made to follow
	}
	s.entry.Crossings = append(s.entry.Crossings, c)
	return c.N
}

// commit makes everything that has happened one line, and syncs it.
func (s *Supervisor) commit() error {
	if len(s.entry.Crossings) == 0 {
		return nil
	}
	s.log.entries++
	s.entry.Seq = s.log.entries
	if err := s.file.write(s.entry.line()); err != nil {
		return err
	}
	s.entry = Entry{}
	return s.file.sync()
}

func (s *Supervisor) send(id any, answer object) error {
	answer["id"] = id
	line, err := encode(answer)
	if err != nil {
		return err
	}
	return s.file.step(func() error {
		_, err := s.out.Write(append(line, '\n'))
		return err
	})
}
