package main

import "testing"

// These follow the spec, and a person would call most of them wrong. They are
// here so that SEAMS.md says only what is true. Each is as small as I could
// make it.
func TestWhereTheRulesAreWrong(t *testing.T) {
	t.Parallel()
	at := func(c *child, name string) pt {
		_, items := c.state()
		return where(items)[name]
	}
	one := Object{"letter": "x"}
	for name, example := range map[string]func(t *testing.T, c *child){
		"what hangs on a combined thing is left behind": func(t *testing.T, c *child) {
			a := c.does("human", draw(pt{0, 0}))
			note := c.does("ai", place(mark(pt{}), 10, 0, a))
			char := c.does("human", combine("char", one, a))
			c.does("human", move(char, 500, 0))
			same(t, "the note", at(c, note), pt{10, 0}) // moving a would have taken it along
		},
		"undoing a combine moves part of it": func(t *testing.T, c *child) {
			q := c.does("ai", draw(pt{0, 0}))
			a := c.does("human", draw(pt{100, 0}))
			b := c.does("human", place(mark(pt{}), 110, 0, q))
			char := c.does("human", combine("char", one, a, b)) // b is 10 from a
			c.does("ai", move(q, 500, 0))                       // the char stays
			c.does("human", undo(char))
			same(t, "a and b", []pt{at(c, a), at(c, b)}, []pt{{100, 0}, {610, 0}})
		},
		"undo puts a thing where it never was": func(t *testing.T, c *child) {
			b := c.does("ai", draw(pt{0, 0}))
			a := c.does("human", place(mark(pt{}), 10, 0, b))
			moved := c.does("human", move(a, 50, 0, center))
			c.does("ai", move(b, 500, 0))
			c.does("human", undo(moved))
			same(t, "it was at 10, then 50", at(c, a), pt{510, 0})
		},
		"a combine lands on things that had come apart": func(t *testing.T, c *child) {
			q := c.does("human", draw(pt{0, 0}))
			a := c.does("human", draw(pt{100, 0}))
			b := c.does("human", place(mark(pt{}), 110, 0, q))
			ai := c.given("ai")
			c.does("human", move(q, 500, 0))
			char := c.lands(act("ai", ai, combine("char", one, a, b)))
			places := c.get(c.find(char).Thing).field("at").([]any)
			same(t, "the second stroke", places[1].(map[string]any)["dx"], any(510.0)) // the AI saw 10
		},
		"a removed thing still ties others together": func(t *testing.T, c *child) {
			top := c.does("human", draw(pt{0, 0}))
			middle := c.does("human", place(mark(pt{}), 10, 0, top))
			low := c.does("ai", place(mark(pt{}), 10, 0, middle))
			c.does("human", remove(middle))
			c.loses(act("human", c.given("human"), move(top, 0, 0, low)), "from itself", top, low)
			c.does("human", move(top, 500, 0))
			same(t, "it goes along", at(c, low), pt{520, 0})
		},
		"each moves theirs next to the other's": func(t *testing.T, c *child) {
			a, b := c.does("human", draw(pt{0, 0})), c.does("ai", draw(pt{9, 9}))
			ai := c.given("ai")
			moved := c.does("human", move(a, 1, 1, b))
			c.loses(act("ai", ai, move(b, 1, 1, a)), "from itself", b, moved) // though b is as it was
		},
		"an undo would hang a thing on itself": func(t *testing.T, c *child) {
			b := c.does("ai", draw(pt{0, 0}))
			a := c.does("human", place(mark(pt{}), 10, 0, b))
			moved := c.does("human", move(a, 50, 0, center))
			c.does("ai", move(b, 1, 1, a))
			c.loses(act("human", c.given("human"), undo(moved)), "from itself", moved)
		},
		"a thing does not say who put it back": func(t *testing.T, c *child) {
			a := c.does("ai", draw(pt{0, 0}))
			c.does("human", undo(c.does("human", remove(a))))
			found := map[string]string{}
			c.makers(c.find(a).Last, found)
			for _, who := range found {
				same(t, "all that is found", who, "ai")
			}
		},
		"a thing placed by its name forgets who drew it": func(t *testing.T, c *child) {
			a := c.does("human", draw(pt{0, 0}, pt{3, 7}))
			b := c.does("ai", place(c.find(a).Thing, 50, 50)) // and not a copy
			found := map[string]string{}
			c.makers(b, found)
			for _, who := range found {
				same(t, "all that is found", who, "ai")
			}
		},
		"both remove the same thing": func(t *testing.T, c *child) {
			a := c.does("human", draw(pt{0, 0}))
			ai := c.given("ai")
			c.does("human", remove(a))
			c.loses(act("ai", ai, remove(a)), "no longer on the canvas")
		},
		"undo needs a new frame": func(t *testing.T, c *child) {
			f := c.given("human")
			a := c.lands(act("human", f, draw(pt{0, 0})))
			c.loses(act("human", f, undo(a)), "in your frame", a)
		},
		"twice from one frame is one act": func(t *testing.T, c *child) {
			f := c.given("human")
			a, b := c.lands(act("human", f, draw(pt{0, 0}))), c.lands(act("human", f, draw(pt{0, 0})))
			same(t, "two items", len(c.items()), 2)
			same(t, "one act", c.get(a).Parts[1], c.get(b).Parts[1])
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			c := newJournal(t).open()
			example(t, c)
			c.close()
		})
	}
}
