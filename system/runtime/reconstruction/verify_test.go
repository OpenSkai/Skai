package reconstruction

import (
	"context"
	"testing"
)

type fun func(string) string

func (f fun) Evaluate(_ context.Context, s string) (string, error) { return f(s), nil }
func TestBaseline(t *testing.T) {
	id := fun(func(s string) string { return s })
	constant := fun(func(string) string { return "" })
	s := Samples("", "", Suite{})
	if len(s.Samples) != Baseline {
		t.Fatal(len(s.Samples))
	}
	for _, pair := range []struct {
		a, b  fun
		match bool
	}{{id, id, true}, {id, constant, false}, {constant, constant, false}} {
		e, err := Verify(context.Background(), "inputs", s, pair.a, pair.b)
		if err != nil {
			t.Fatal(err)
		}
		if e.Matched() {
			t.Fatal("missing package tests")
		}
		e.TestsPassed = true
		if e.Matched() != pair.match {
			t.Fatal(e)
		}
	}
}
