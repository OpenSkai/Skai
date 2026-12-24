package acceptance

import (
	"fmt"
	"math/rand"
	"os"
	"slices"
	"sort"
	"sync/atomic"
	"testing"
	"time"

	f "first"
)

func input(h f.H) f.Input {
	var in f.Input
	if err := h.Value(&in); err != nil {
		panic(err)
	}
	return in
}

// A test core, with no change to the supervisor, writing all declared places.
func fill(h f.H) f.H {
	in := input(h)
	w := map[string]f.H{}
	for _, c := range in.Cells {
		w[c.Key] = in.Body
	}
	return f.New(f.Output{Writes: w, Reply: in.Body})
}

type result struct {
	r   f.Reply
	err error
}

func start(s *f.Store, q f.Request) <-chan result {
	ch := make(chan result, 1)
	go func() { r, e := s.Do(q); ch <- result{r, e} }()
	return ch
}
func await[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(5 * time.Second):
		t.Fatal("operation blocked")
	}
	panic("unreachable")
}

func TestConflict(t *testing.T) {
	path := pathFor(t, "changed-back")
	begun, release := make(chan f.Input, 1), make(chan struct{})
	cfg := f.Config{Cores: map[string]f.Core{
		"fill": fill,
		"slow": func(h f.H) f.H { begun <- input(h); <-release; return fill(h) },
	}}
	s := open(t, path, cfg)
	defer s.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	a, b := f.New("A"), f.New("B")
	do(t, s, req("a", "1", "fill", 0, a, "x"), "ok")
	attempt := req("a", "slow", "slow", 1, f.New("C"), "x", "y")
	loser := start(s, attempt)
	same(t, await(t, begun).Cells, []f.Cell{{Key: "x", Data: a, Rev: 1, Owner: "a"}, {Key: "y"}})
	other := await(t, start(s, req("b", "1", "fill", 1, b, "elsewhere")))
	same(t, other.err, nil)
	same(t, other.r.Status, "ok")
	do(t, s, req("a", "2", "fill", 1, b, "x"), "ok")
	do(t, s, req("a", "3", "fill", 3, a, "x"), "ok")
	close(release)
	got := await(t, loser)
	same(t, got.err, nil)
	same(t, got.r.Status, "conflict")
	same(t, do(t, s, attempt, "conflict"), got.r)
	same(t, s.Snapshot(5), s.Snapshot(4))
	var publishes []crossing
	for _, c := range history(t, path) {
		if c.Fn == f.New("publish") {
			publishes = append(publishes, c)
		}
	}
	same(t, len(publishes), 5)
	if !slices.Contains(publishes[4].Deps, publishes[3].N) {
		t.Fatal("conflict does not name competing publication")
	}
}

func TestAtomic(t *testing.T) {
	path := pathFor(t, "atomic")
	cfg := f.Config{Cores: map[string]f.Core{
		"fill":   fill,
		"reject": func(f.H) f.H { return f.New(f.Output{Writes: map[string]f.H{"new": f.New(2)}, Failure: "invalid"}) },
		"panic":  func(f.H) f.H { panic("bad input") },
	}}
	s := open(t, path, cfg)
	do(t, s, req("b", "1", "fill", 0, f.New(1), "taken"), "ok")
	do(t, s, req("a", "1", "fill", 1, f.New(2), "new", "taken"), "forbidden")
	do(t, s, req("a", "2", "reject", 1, f.New(3), "new"), "failed")
	do(t, s, req("a", "3", "panic", 1, f.New(4), "new"), "failed")
	want := []f.Cell{{Key: "taken", Owner: "b", Rev: 1, Data: f.New(1)}}
	same(t, s.Snapshot(4), want)
	same(t, s.Close(), nil)
	s = open(t, path, cfg)
	defer s.Close()
	same(t, s.Snapshot(4), want)
}

func TestReplayAndVerify(t *testing.T) {
	path := pathFor(t, "drift")
	var calls atomic.Int32
	cfg := f.Config{Cores: map[string]f.Core{"bad": func(f.H) f.H {
		return f.New(f.Output{Reply: f.New(calls.Add(1))})
	}}}
	s := open(t, path, cfg)
	for i := 1; i <= 2; i++ {
		same(t, do(t, s, req("a", fmt.Sprint(i), "bad", 0, f.New(0)), "ok").Data, f.New(i))
	}
	same(t, s.Close(), nil)
	before, err := os.ReadFile(path)
	same(t, err, nil)
	s = open(t, path, cfg)
	defer s.Close()
	same(t, calls.Load(), int32(2))
	var want []int
	var in f.H
	var answers []f.H
	for _, c := range history(t, path) {
		if c.Fn == f.New("core/bad") {
			if in != "" {
				same(t, c.Input, in)
			}
			in = c.Input
			want = append(want, c.N)
			answers = append(answers, c.Output)
		}
	}
	same(t, len(want), 2)
	same(t, s.Verify(), want)
	same(t, s.Observed(f.New("core/bad"), in), answers)
	after, err := os.ReadFile(path)
	same(t, err, nil)
	same(t, string(after), string(before))
}

func TestModel(t *testing.T) {
	path := pathFor(t, "model")
	cfg := f.Config{Cores: map[string]f.Core{"fill": fill}}
	s := open(t, path, cfg)
	defer func() { s.Close() }()
	rng := rand.New(rand.NewSource(97))
	frames := []map[string]f.Cell{{}}
	for i := 1; i <= 72; i++ {
		key := fmt.Sprint(rng.Intn(7))
		who := "a"
		if rng.Intn(3) == 0 {
			who = "b"
		}
		frame := i - 1
		if rng.Intn(3) == 0 {
			frame = rng.Intn(i)
		}
		data := f.New(rng.Intn(4))
		current := frames[i-1]
		old := current[key]
		// Avoid assuming priority between owner rejection and stale input.
		if old.Owner != "" && old.Owner != who {
			frame = i - 1
		}
		next := map[string]f.Cell{}
		for k, c := range current {
			next[k] = c
		}
		status := "ok"
		switch {
		case old.Rev != frames[frame][key].Rev:
			status = "conflict"
		case old.Owner != "" && old.Owner != who:
			status = "forbidden"
		default:
			next[key] = f.Cell{Key: key, Data: data, Owner: who, Rev: i}
		}
		q := req(who, fmt.Sprint(i), "fill", frame, data, key)
		r := do(t, s, q, status)
		same(t, r.Seq, i)
		frames = append(frames, next)
		if i%9 == 0 {
			same(t, s.Close(), nil)
			s = open(t, path, cfg)
			same(t, do(t, s, q, status), r)
		}
		for _, j := range []int{i, 1 + rng.Intn(i)} {
			var want []f.Cell
			for _, c := range frames[j] {
				want = append(want, c)
			}
			sort.Slice(want, func(a, b int) bool { return want[a].Rev < want[b].Rev })
			same(t, s.Snapshot(j), want)
		}
	}
}
