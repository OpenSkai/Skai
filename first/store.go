package first

import (
	"cmp"
	"errors"
	"os"
	"slices"
	"sort"
	"strings"
	"sync"
)

type identity struct{ actor, id string }

func (q Request) key() identity { return identity{q.Actor, q.ID} }
func (q Request) same(other Request) bool {
	return q.key() == other.key() && q.Core == other.Core && q.Frame == other.Frame && q.Body == other.Body && slices.Equal(q.Keys, other.Keys)
}

type call struct {
	request Request
	done    chan struct{}
	reply   Reply
	err     error
}

type Store struct {
	cfg     Config
	file    *os.File
	mu      sync.Mutex
	closed  bool
	failed  error
	active  sync.WaitGroup
	running map[identity]*call

	// All persistent information below is derived in apply.
	log     []batch
	history map[string][]Cell
	replies map[identity]int
}

func (s *Store) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return errClosed
	}
	s.closed = true
	s.mu.Unlock()
	s.active.Wait()
	return s.file.Close()
}

type publication struct {
	Reply  Reply
	Writes map[string]H
}

// apply folds an already-recorded outcome. No actor, core or effect is needed.
func (s *Store) apply(b batch) error {
	last := b.last()
	if b.Reply.Seq != b.Seq {
		return errors.New("invalid reply sequence")
	}
	if last.Fn == New("publish") {
		var p publication
		if last.Output.Value(&p) != nil || p.Reply != b.Reply || (p.Reply.Status != "ok" && len(p.Writes) > 0) {
			return errors.New("invalid publication")
		}
		for key, data := range p.Writes {
			c := Cell{key, b.Seq, data, b.Request.Actor}
			s.history[key] = append(s.history[key], c)
		}
	} else if last.Output != "" || b.Reply.Status != "uncertain" {
		return errors.New("expected publication or intent")
	}
	s.log = append(s.log, b)
	s.replies[b.Request.key()] = b.Seq
	return nil
}

func (s *Store) At() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.log)
}

// Current reads take the last revision directly. Only stale frames need search.
func (s *Store) cell(key string, frame int) Cell {
	versions := s.history[key]
	n := len(versions)
	if n > 0 && versions[n-1].Rev > frame {
		n = sort.Search(n, func(i int) bool { return versions[i].Rev > frame })
	}
	if n == 0 {
		return Cell{Key: key}
	}
	return versions[n-1]
}

func (s *Store) Snapshot(frame int) []Cell {
	s.mu.Lock()
	if frame < 0 || frame > len(s.log) {
		s.mu.Unlock()
		return nil
	}
	cells := make([]Cell, 0, len(s.history))
	for key := range s.history {
		if c := s.cell(key, frame); c.Rev > 0 {
			cells = append(cells, c)
		}
	}
	s.mu.Unlock()
	slices.SortFunc(cells, func(a, b Cell) int {
		if a.Rev != b.Rev {
			return cmp.Compare(a.Rev, b.Rev)
		}
		return cmp.Compare(a.Key, b.Key)
	})
	return cells
}

// Batches are immutable after append. Keep the lock only to read the slice header.
func (s *Store) prefix() []batch {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.log
}

func (s *Store) Observed(function, input H) []H {
	var results []H
	for _, b := range s.prefix() {
		for _, r := range b.Crossings {
			if r.Fn == function && r.Input == input && r.Output != "" {
				results = append(results, r.Output)
			}
		}
	}
	return results
}

// Verify checks only deterministic claims. Missing definitions cannot verify.
func (s *Store) Verify() []int {
	var bad []int
	for _, b := range s.prefix() {
		for _, r := range b.Crossings {
			var name string
			if r.Fn.Value(&name) != nil {
				continue
			}
			if key, ok := strings.CutPrefix(name, "core/"); ok {
				core := s.cfg.Cores[key]
				if core == nil || reduce(core, r.Input) != r.Output {
					bad = append(bad, r.N)
				}
			}
		}
	}
	return bad
}
