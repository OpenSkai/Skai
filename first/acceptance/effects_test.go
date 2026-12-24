package acceptance

import (
	"sync/atomic"
	"testing"

	f "first"
)

func observe(h f.H) f.H {
	in := input(h)
	if in.Result == "" {
		return f.New(f.Output{Effect: "read", Arg: in.Body})
	}
	return f.New(f.Output{Writes: map[string]f.H{in.Cells[0].Key: in.Result}, Reply: in.Result})
}

func external(e f.Effect) f.Config {
	return f.Config{Cores: map[string]f.Core{"observe": observe, "fill": fill},
		Effects: map[string]f.Effect{"read": e},
		Allow:   func(who, op string) bool { return who == "a" && op == "read" }}
}

func TestAuthority(t *testing.T) {
	path := pathFor(t, "authority")
	var calls atomic.Int32
	cfg := external(func(h f.H) f.H { calls.Add(1); return h })
	s := open(t, path, cfg)
	do(t, s, req("b", "1", "observe", 0, f.New(1), "x"), "forbidden")
	do(t, s, req("a", "1", "fill", 0, f.New(0), "x"), "ok")
	do(t, s, req("a", "2", "observe", 0, f.New(1), "x"), "conflict")
	same(t, s.Close(), nil)
	cfg.Allow = nil
	s = open(t, path, cfg)
	defer s.Close()
	do(t, s, req("a", "3", "observe", 2, f.New(1), "x"), "forbidden")
	same(t, calls.Load(), int32(0))
}

func TestEffectConflict(t *testing.T) {
	path := pathFor(t, "effect-conflict")
	var calls atomic.Int32
	begun, release := make(chan f.H, 2), make(chan struct{})
	cfg := external(func(h f.H) f.H { calls.Add(1); begun <- h; <-release; return f.New(17) })
	s := open(t, path, cfg)
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	q := req("a", "id", "observe", 0, f.New(16), "x")
	one := start(s, q)
	same(t, await(t, begun), q.Body)
	two := start(s, q)
	other := await(t, start(s, req("a", "change", "fill", 0, f.New(9), "x")))
	same(t, other.err, nil)
	same(t, other.r.Status, "ok")
	close(release)
	got := await(t, one)
	same(t, got.err, nil)
	same(t, got.r.Status, "conflict")
	same(t, got.r.Data, f.New(17))
	same(t, await(t, two), got)
	same(t, s.Close(), nil)
	s = open(t, path, cfg)
	defer s.Close()
	same(t, do(t, s, q, "conflict"), got.r)
	same(t, s.Snapshot(s.At())[0].Data, f.New(9))
	same(t, s.Observed(f.New("effect/read"), q.Body), []f.H{f.New(17)})
	same(t, len(s.Verify()), 0)
	same(t, calls.Load(), int32(1))
	var pending int
	for _, c := range history(t, path) {
		if c.Fn == f.New("effect/read") && c.Output == "" {
			pending = c.N
		}
		if c.Of != 0 {
			if pending == 0 {
				t.Fatal("completion without intent")
			}
			same(t, c.Of, pending)
			same(t, c.Output, f.New(17))
			pending = -1
		}
	}
	same(t, pending, -1)
}

func TestUnknown(t *testing.T) {
	path := pathFor(t, "uncertain")
	var calls atomic.Int32
	cfg := external(func(f.H) f.H { calls.Add(1); panic("disconnected") })
	s := open(t, path, cfg)
	q := req("a", "1", "observe", 0, f.New("file"), "x")
	r := do(t, s, q, "uncertain")
	same(t, s.Close(), nil)
	s = open(t, path, cfg)
	defer s.Close()
	same(t, do(t, s, q, "uncertain"), r)
	same(t, len(s.Observed(f.New("effect/read"), q.Body)), 0)
	same(t, len(s.Snapshot(s.At())), 0)
	same(t, calls.Load(), int32(1))
}
