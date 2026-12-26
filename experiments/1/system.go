package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

// System is a log, and what can be worked out from it.
type System struct {
	log       *os.File
	Handles   map[HandleAddr]Handle
	Relations map[RelationAddr]Relation
	Cores     []*Core
}

// line is one relation in the log, with the handles that were not there before it.
type line struct {
	Relation Relation
	Handles  []Handle
}

// Boot makes a handle out of nothing, and a core that has it on both sides of its head.
// Nothing is written until the core does something.
func (s *System) Boot(content any) *Core {
	seed := Handle{Source: Artifact{content}}
	s.Handles[seed.Addr()] = seed
	c := &Core{UUID: newUUID(), NextRelation: Head{Drives: seed.Addr(), PointsTo: seed.Addr()}}
	s.Cores = append(s.Cores, c)
	return c
}

// Step makes a core's next relation happen, and moves its head to what came out.
func (s *System) Step(c *Core) error {
	head, id := c.NextRelation, newUUID()
	if head.PointsTo == head.Drives {
		id = c.UUID // the first relation. This is how the core is found again
	}
	r, err := s.relate(id, head.PointsTo, head.Drives)
	if err != nil {
		return err
	}
	c.NextRelation.PointsTo = r.Output
	return nil
}

// relate gives an input to a function, and writes down what happened before anybody hears of it.
func (s *System) relate(id string, input, function HandleAddr) (Relation, error) {
	r := Relation{ID: id, At: time.Now().UTC(), Input: input, Function: function}
	content, err := run(s.Handles[function], s.Handles[input])
	if err != nil {
		return r, err
	}
	out := Handle{MadeFrom: r.Addr(), Source: Artifact{content}}
	r.Output = out.Addr()

	l := line{Relation: r, Handles: []Handle{out}}
	if input == function {
		l.Handles = []Handle{s.Handles[function], out}
	}
	text, err := json.Marshal(l)
	if err != nil {
		return r, err
	}
	if _, err := s.log.Write(append(text, '\n')); err != nil {
		return r, err
	}
	if err := s.log.Sync(); err != nil {
		return r, err
	}
	s.Handles[r.Output], s.Relations[r.Addr()] = out, r
	return r, nil
}

// run is the only runner there is: the function is a shell program, given the input on stdin.
func run(function, input Handle) (any, error) {
	code, ok := function.Source.Content.(string)
	if !ok {
		return nil, errors.New("the function is not a program")
	}
	cmd := exec.Command("/bin/sh", "-c", code)
	cmd.Stdin = strings.NewReader(fmt.Sprint(input.Source.Content))
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

// Open reads a log and works out what is now. It runs nothing.
func Open(path string) (*System, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	s := &System{log: f, Handles: map[HandleAddr]Handle{}, Relations: map[RelationAddr]Relation{}}
	text, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	in := json.NewDecoder(bytes.NewReader(text))
	for n := 1; ; n++ {
		var l line
		if err := in.Decode(&l); err == io.EOF {
			return s, nil
		} else if err != nil {
			return nil, fmt.Errorf("relation %d: %w", n, err)
		}
		if err := s.take(l); err != nil {
			return nil, fmt.Errorf("relation %d: %w", n, err)
		}
	}
}

// take adds one relation from the log, and moves the head it belongs to.
func (s *System) take(l line) error {
	r := l.Relation
	for _, h := range l.Handles {
		s.Handles[h.Addr()] = h
	}
	out, known := s.Handles[r.Output]
	if !known || out.MadeFrom != r.Addr() {
		return errors.New("its output was not made from it")
	}
	for _, a := range []HandleAddr{r.Input, r.Function} {
		if _, known := s.Handles[a]; !known {
			return fmt.Errorf("nobody knows %s", a)
		}
	}
	s.Relations[r.Addr()] = r
	if r.Input == r.Function {
		s.Cores = append(s.Cores, &Core{UUID: r.ID, NextRelation: Head{Drives: r.Function, PointsTo: r.Output}})
		return nil
	}
	for _, c := range s.Cores {
		if c.NextRelation == (Head{Drives: r.Function, PointsTo: r.Input}) {
			c.NextRelation.PointsTo = r.Output
			return nil
		}
	}
	return errors.New("no core was about to do this")
}
