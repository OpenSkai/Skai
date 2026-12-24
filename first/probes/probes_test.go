// These probes were withheld from the builder and the acceptance author.
package probes

import (
	"encoding/json"
	"first"
	"first/canvas"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func journal(t *testing.T) string {
	dir := os.Getenv("SKAI_LOGS")
	if dir == "" {
		dir = t.TempDir()
	}
	path := filepath.Join(dir, t.Name()+".jsonl")
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func open(t *testing.T, path string, c first.Config) *first.Store {
	s, err := first.Open(path, c)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func submit(t *testing.T, s *first.Store, q first.Request, want string) first.Reply {
	r, err := s.Do(q)
	if err != nil || r.Status != want {
		t.Fatalf("%+v => %+v %v, want %s", q, r, err, want)
	}
	return r
}

func TestInkAfterUndo(t *testing.T) {
	path := journal(t)
	s := open(t, path, canvas.Config())
	a := first.Request{ID: "one", Actor: "studio", Core: "mark/1", Keys: []string{"one"}, Body: first.New(canvas.Mark{Color: "#2159b3", Size: 4.5, Points: [][]float64{{-1.0000000000000002, 2}, {-0.9, 2}}})}
	saved := submit(t, s, a, "ok")
	// Caller memory cannot rewrite an earlier request.
	a.Keys[0] = "two"
	b := a
	b.ID = "two"
	submit(t, s, b, "ok")
	submit(t, s, first.Request{ID: "c", Actor: "ai", Core: "char/1", Keys: []string{"c", "one", "two"}, Frame: 2, Body: first.New("mark")}, "ok")
	submit(t, s, first.Request{ID: "u", Actor: "studio", Core: "undo/1", Keys: []string{"one"}, Frame: 3, Body: first.New(nil)}, "ok")
	before := s.Snapshot(4)
	if len(canvas.Marks(before)) != 1 || len(before[1].Data.Parts()) != 2 {
		t.Fatal(before)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = open(t, path, canvas.Config())
	a.Keys = []string{"one"}
	if submit(t, s, a, "ok") != saved || s.At() != 4 || !reflect.DeepEqual(s.Snapshot(4), before) || len(canvas.Marks(s.Snapshot(2))) != 2 {
		t.Fatal("projection or history drift")
	}
}

func TestEffectABA(t *testing.T) {
	path := journal(t)
	entered, finish := make(chan struct{}), make(chan struct{})
	cfg := first.Config{Cores: map[string]first.Core{"put": func(h first.H) first.H {
		var in first.Input
		if err := h.Value(&in); err != nil {
			panic(err)
		}
		if in.Body == first.New("ask") && in.Result == "" {
			return first.New(first.Output{Effect: "observe", Arg: in.Cells[0].Data})
		}
		return first.New(first.Output{Writes: map[string]first.H{"x": in.Body}})
	}}, Effects: map[string]first.Effect{"observe": func(h first.H) first.H { close(entered); <-finish; return first.New("already done", h) }}, Allow: func(a, e string) bool { return true }}
	s := open(t, path, cfg)
	req := func(id, value string) first.Request {
		return first.Request{ID: id, Actor: "a", Core: "put", Frame: s.At(), Keys: []string{"x"}, Body: first.New(value)}
	}
	submit(t, s, req("1", "a"), "ok")
	q := req("2", "ask")
	done := make(chan first.Reply, 1)
	go func() { r, _ := s.Do(q); done <- r }()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("no effect")
	}
	submit(t, s, req("3", "b"), "ok")
	submit(t, s, req("4", "a"), "ok")
	close(finish)
	r := <-done
	if r.Status != "conflict" || r.Data != first.New("already done", first.New("a")) {
		t.Fatal(r)
	}
	s.Close()
	s = open(t, path, first.Config{})
	if submit(t, s, q, "conflict") != r || s.Snapshot(s.At())[0].Rev != 4 {
		t.Fatal("lost historical outcome")
	}
}

func TestNumericIdentity(t *testing.T) {
	path := journal(t)
	s := open(t, path, first.Config{Cores: map[string]first.Core{"echo": func(h first.H) first.H { return first.New(first.Output{Reply: h}) }}})
	for _, v := range []string{"9007199254740992", "9007199254740993", "1.0", "1"} {
		submit(t, s, first.Request{Actor: "p", ID: v, Core: "echo", Body: first.New(json.RawMessage(v))}, "ok")
	}
	if len(s.Observed(first.New("actor/p"), first.New(0))) != 4 {
		t.Fatal("lost repeated frame")
	}
}

// Both actors have the same base. One loses a shared name yet can still
// submit an unrelated stroke from that very same frame.
func TestSharedFrame(t *testing.T) {
	path := journal(t)
	s := open(t, path, canvas.Config())
	body := first.New(canvas.Mark{Color: "#118375", Size: 7, Points: [][]float64{{.1, .2}}})
	q := first.Request{Actor: "left", ID: "1", Core: "mark/1", Body: body, Keys: []string{"shared"}}
	submit(t, s, q, "ok")
	q.Actor = "right"
	lost := submit(t, s, q, "conflict")
	q.ID = "2"
	q.Keys = []string{"independent"}
	submit(t, s, q, "ok")
	if len(canvas.Marks(s.Snapshot(3))) != 2 {
		t.Fatal("unrelated creation lost")
	}
	s.Close()
	s = open(t, path, canvas.Config())
	q.ID = "1"
	q.Keys = []string{"shared"}
	if submit(t, s, q, "conflict") != lost {
		t.Fatal("loser cannot recover reply")
	}
}
