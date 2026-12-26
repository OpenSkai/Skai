package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func open(t *testing.T, path string) *System {
	t.Helper()
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.log.Close() })
	return s
}

func step(t *testing.T, s *System, c *Core, times int) {
	t.Helper()
	for range times {
		if err := s.Step(c); err != nil {
			t.Fatal(err)
		}
	}
}

func now(s *System, c *Core) any { return s.Handles[c.NextRelation.PointsTo].Source.Content }

func TestCounts(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "log"))
	c := s.Boot(counter)
	for _, want := range []string{"0", "1", "2"} {
		step(t, s, c, 1)
		if got := now(s, c); got != want {
			t.Fatalf("got %v, want %s", got, want)
		}
	}
}

func TestRestartFindsTheSameCore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	s := open(t, path)
	c := s.Boot(counter)
	step(t, s, c, 3)
	again := open(t, path)
	if len(again.Cores) != 1 || *again.Cores[0] != *c {
		t.Fatalf("got %+v, want %+v", again.Cores, *c)
	}
	step(t, again, again.Cores[0], 1)
	if got := now(again, again.Cores[0]); got != "3" {
		t.Fatalf("it went on with %v", got)
	}
}

func TestTwoCoresOfOneCodeStayApart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	s := open(t, path)
	a, b := s.Boot(counter), s.Boot(counter)
	step(t, s, a, 1)
	step(t, s, b, 1) // both are at 0 now
	step(t, s, a, 2)
	again := open(t, path)
	if len(again.Cores) != 2 || *again.Cores[0] != *a || *again.Cores[1] != *b {
		t.Fatalf("got %+v and %+v", *again.Cores[0], *again.Cores[1])
	}
}

func TestEverythingLeadsBackToTheSeed(t *testing.T) {
	s := open(t, filepath.Join(t.TempDir(), "log"))
	c := s.Boot(counter)
	step(t, s, c, 5)
	at, steps := c.NextRelation.PointsTo, 0
	for ; s.Handles[at].MadeFrom != ""; steps++ {
		at = s.Relations[s.Handles[at].MadeFrom].Input
	}
	if at != c.NextRelation.Drives || steps != 5 {
		t.Fatalf("after %d steps back it ended at %s", steps, at)
	}
}

func TestAChangedPastIsNoticed(t *testing.T) {
	path := filepath.Join(t.TempDir(), "log")
	s := open(t, path)
	step(t, s, s.Boot(counter), 3)
	text, _ := os.ReadFile(path)
	changed := strings.Replace(string(text), `"Content":"1"`, `"Content":"7"`, 1)
	if changed == string(text) {
		t.Fatal("nothing was changed")
	}
	os.WriteFile(path, []byte(changed), 0o600)
	if _, err := Open(path); err == nil {
		t.Fatal("it was opened")
	}
}
