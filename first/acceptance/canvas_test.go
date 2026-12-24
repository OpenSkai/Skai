// Black-box checks built from SPEC.md. Keep the journal even after a failed assertion.
package acceptance

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	f "first"
	"first/canvas"
)

func pathFor(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name+".jsonl")
	if dir := os.Getenv("SKAI_LOGS"); dir != "" {
		t.Cleanup(func() {
			data, err := os.ReadFile(path)
			if err == nil {
				err = os.MkdirAll(dir, 0755)
			}
			if err == nil {
				err = os.WriteFile(filepath.Join(dir, filepath.Base(path)), data, 0600)
			}
			if err != nil {
				t.Error(err)
			}
		})
	}
	return path
}

func open(t *testing.T, path string, cfg f.Config) *f.Store {
	t.Helper()
	s, err := f.Open(path, cfg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func same(t *testing.T, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}
func do(t *testing.T, s *f.Store, q f.Request, status string) f.Reply {
	t.Helper()
	r, err := s.Do(q)
	if err != nil || r.Status != status {
		t.Fatalf("Do(%+v) = %+v, %v; want %s", q, r, err, status)
	}
	return r
}
func req(who, id, core string, frame int, body f.H, keys ...string) f.Request {
	return f.Request{Actor: who, ID: id, Core: core, Frame: frame, Keys: keys, Body: body}
}

type crossing struct {
	N, Of             int
	Fn, Input, Output f.H
	Deps              []int
}

func history(t *testing.T, path string) []crossing {
	t.Helper()
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	var out []crossing
	d := json.NewDecoder(file)
	for seq := 1; d.More(); seq++ {
		var line struct {
			Seq       int
			Crossings []crossing
		}
		if err = d.Decode(&line); err != nil {
			t.Fatal(err)
		}
		same(t, line.Seq, seq)
		if len(line.Crossings) == 0 {
			t.Fatal("empty batch")
		}
		for _, c := range line.Crossings {
			same(t, c.N, len(out)+1)
			for _, n := range c.Deps {
				if n <= 0 || n >= c.N {
					t.Fatalf("bad dependency %+v", c)
				}
			}
			out = append(out, c)
		}
	}
	return out
}

func TestOrigins(t *testing.T) {
	path := pathFor(t, "origins")
	s := open(t, path, canvas.Config())
	m := canvas.Mark{Color: "#2159b3", Size: 4.125, Points: [][]float64{{-1.0000000000000002, 0.000000000000001}, {0.25, 3.1}}}
	body := f.New(m)
	same(t, body.ID(), fmt.Sprintf("%x", sha256.Sum256([]byte(body))))
	q := req("a", "1", "mark/1", 0, body, "left")
	saved := do(t, s, q, "ok")
	same(t, saved.Seq, 1)
	same(t, do(t, s, q, "ok"), saved)
	do(t, s, req("a", "2", "mark/1", 0, body, "right"), "ok")
	do(t, s, req("b", "1", "mark/1", 0, body, "top"), "ok")
	tap := canvas.Mark{Color: "black", Size: 1, Points: [][]float64{{42, 1}}}
	do(t, s, req("a", "3", "mark/1", 0, f.New(tap), "dot"), "ok")
	same(t, canvas.Marks(s.Snapshot(4)), []canvas.Mark{m, m, m, tap})
	do(t, s, req("b", "2", "char/1", 4, f.New("i"), "letter", "left", "dot"), "ok")
	frozen := s.Snapshot(5)
	letter := frozen[4].Data
	same(t, letter, f.New("i", f.New("mark", body), f.New("mark", f.New(tap))))
	same(t, letter.Parts()[0].Parts()[0], body)
	// Mutating returned data must not change a stored frame.
	s.Snapshot(5)[0].Data = f.New("fake")
	do(t, s, req("b", "3", "undo/1", 5, f.New(nil), "left"), "forbidden")
	same(t, s.Snapshot(6), frozen)
	do(t, s, req("a", "4", "undo/1", 5, f.New(nil), "left"), "ok")
	do(t, s, req("b", "4", "undo/1", 5, f.New(nil), "top"), "ok")
	do(t, s, req("a", "5", "mark/1", 8, body, "left"), "failed")
	same(t, s.Close(), nil)
	s = open(t, path, canvas.Config())
	defer s.Close()
	same(t, s.At(), 9)
	same(t, do(t, s, q, "ok"), saved)
	same(t, s.Snapshot(5), frozen)
	same(t, canvas.Marks(s.Snapshot(9)), []canvas.Mark{m, tap})
	same(t, s.Observed(f.New("actor/a"), f.New(0)), []f.H{body, body, f.New(tap)})
	same(t, len(s.Observed(f.New("core/unrun"), body)), 0)
	same(t, len(s.Verify()), 0)
	q.Body = f.New(tap)
	if _, err := s.Do(q); err == nil {
		t.Fatal("same ID accepted for a different gesture")
	}
	var actors []int
	for _, c := range history(t, path) {
		if c.Output == "" {
			t.Fatal("missing output in pure action")
		}
		if c.Fn == f.New("actor/a") && c.Input == f.New(0) && c.Output == body {
			actors = append(actors, c.N)
		}
	}
	same(t, len(actors), 2)
}

func TestRejectedMarks(t *testing.T) {
	path := pathFor(t, "invalid")
	s := open(t, path, canvas.Config())
	defer s.Close()
	for i, m := range []canvas.Mark{
		{Color: "x", Size: 2},
		{Color: "x", Size: -1, Points: [][]float64{{0, 0}}},
		{Size: 1, Points: [][]float64{{0, 0}}},
		{Color: "x", Size: 2, Points: [][]float64{{0, 0}, {1, 2, 3}}},
	} {
		do(t, s, req("a", fmt.Sprint(i), "mark/1", 0, f.New(m), "K"), "failed")
	}
	same(t, len(s.Snapshot(s.At())), 0)
}
