package main

import (
	"bytes"
	"fmt"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

func smallLog(t *testing.T) *world {
	flags, _ := runs(t, "human", "")
	w := start(t, "small-log-for-damage", flags...)
	story(w)
	w.stop()
	return w
}

// inShards does something for every i below n, a few at once.
func inShards(t *testing.T, n int, do func(t *testing.T, i int)) {
	t.Run("all", func(t *testing.T) {
		for shard := range 4 {
			t.Run(fmt.Sprint(shard), func(t *testing.T) {
				t.Parallel()
				for i := shard; i < n; i += 4 {
					do(t, i)
				}
			})
		}
	})
}

func TestS14ChangedBytes(t *testing.T) {
	data := smallLog(t).data()
	last := bytes.LastIndexByte(data[:len(data)-1], '\n') + 1
	var opens atomic.Int32
	inShards(t, len(data), func(t *testing.T, i int) {
		flip := []byte{1, 0x20, 0x80}[i%3]
		bad := bytes.Clone(data)
		bad[i] ^= flip
		_, kept, err := readLog(bad)
		if err == nil {
			opens.Add(1)
		}
		if i == len(data)-1 { // the newline: now it is a last line that was being written
			if err != nil || kept != last {
				t.Fatalf("%d, %v", kept, err)
			}
		} else if err == nil {
			t.Fatalf("byte %d changed by %x opens", i, flip)
		}
	})
	w := newWorld(t, "damaged-in-the-middle")
	w.wrote("a log with one byte changed is read, for every byte of it", object{"bytes": len(data)}, object{"times that it opens": opens.Load()})
	bad := bytes.Clone(data)
	bad[len(data)/2] ^= 1
	w.must(os.WriteFile(w.path, bad, 0o600))
	w.refusesToOpen("entry")
	same(t, "the file", string(w.data()), string(bad))
	if _, err := os.Stat(w.path + ".cut"); err == nil {
		t.Fatal("something was cut")
	}
}

func TestTornLines(t *testing.T) {
	data := smallLog(t).data()
	entries := entriesOf(t, data)
	inShards(t, len(data), func(t *testing.T, i int) { // every length
		l, kept, err := readLog(data[:i])
		if err != nil || kept > i || bytes.Count(data[:i], []byte("\n")) != l.entries+min(1, kept) {
			t.Fatalf("cut to %d: %d entries, %d kept, %v", i, l.entries, kept, err)
		}
	})
	same(t, "all", len(entries), logOf(t, data).entries)

	w := newWorld(t, "torn-last-line")
	keep := bytes.LastIndexByte(data[:len(data)-1], '\n') + 1
	for _, torn := range []string{string(data[keep : len(data)-1]), "x", "\x00\x00\x00"} { // a whole line without its newline too
		w.must(os.WriteFile(w.path, append(bytes.Clone(data[:keep]), torn...), 0o600))
		w.start()
		w.look("human")
		w.stop()
		if !strings.Contains(w.stderr.String(), ".cut") {
			t.Fatal(w.stderr)
		}
		cut, err := os.ReadFile(w.path + ".cut")
		w.must(err)
		same(t, "cut", string(cut), torn)
		if !bytes.HasPrefix(w.data(), data[:keep]) {
			t.Fatal("what was kept changed")
		}
	}
	w.verifies()

	// The first line too, but only if it was going to be ours.
	h := newWorld(t, "torn-header")
	h.must(os.WriteFile(h.path, []byte(header[:5]), 0o600))
	h.start()
	h.look("human")
	h.stop()
	for _, other := range []string{"hello", "hello\n", "skai3-log-v3\n", "\n"} {
		h := newWorld(t, "")
		h.must(os.WriteFile(h.path, []byte(other), 0o600))
		h.refusesToOpen("not a skai3-log-v2")
		same(t, "the file", string(h.data()), other)
	}
	h = newWorld(t, "")
	h.must(os.WriteFile(h.path, []byte("skai3-log-v1\n"), 0o600))
	h.refusesToOpen("skai3-v1 reads")
}

// changed writes a log again with something different in it, and every checksum made right.
func (w *world) changed(data []byte, change func(entries []*Entry) []*Entry) {
	w.t.Helper()
	out := []byte(header)
	for i, e := range change(entriesOf(w.t, data)) {
		e.Seq = i + 1
		out = append(out, e.line()...)
	}
	w.must(os.WriteFile(w.path, out, 0o600))
}

// each gives every crossing, with its entry and what is known up to there.
func each(entries []*Entry, do func(e *Entry, c *Crossing, l *Log)) []*Entry {
	l := newLog()
	for _, e := range entries {
		l.know(e)
		for i := range e.Crossings {
			c := e.Crossings[i]
			do(e, &e.Crossings[i], l)
			l.take(c)
		}
	}
	return entries
}

func TestS17ChangedHistory(t *testing.T) {
	w := smallLog(t)
	data := w.data()
	// swap replaces a handle where it is recorded first, or records it.
	record := func(e *Entry, l *Log, h *Handle) string {
		if l.handles[h.Name] == nil {
			e.Handles = append(e.Handles, h)
			l.handles[h.Name] = h
		}
		return h.Name
	}
	for name, row := range map[string]struct {
		change func(e *Entry, c *Crossing, l *Log) bool // true once it has changed something
		why    string                                   // of a broken crossing, or "" for one that differs
	}{
		"core-output": {func(e *Entry, c *Crossing, l *Log) bool {
			if kind(l.handles[c.F]) != "core" {
				return false
			}
			c.Z = record(e, l, handle(object{"done": "something else"}))
			return true
		}, ""},
		"read-output": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.F != read.Name {
				return false
			}
			c.Z = record(e, l, handle(object{at(6): list{nil, 0.0}}))
			return true
		}, ""},
		"put-output": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.F != put.Name {
				return false
			}
			c.Z = record(e, l, handle(object{"act": 4.0, "by": "human", "put": object{}}, l.handles[c.X].Parts[0]))
			return true
		}, ""},
		"step-of-another-act": {func(e *Entry, c *Crossing, l *Log) bool {
			if x := l.handles[c.X]; kind(l.handles[c.F]) == "core" && c.N > 15 {
				c.X = record(e, l, handle("step", x.Parts[0], x.Parts[1], x.Parts[2], nothing.Name))
				return true
			}
			return false
		}, "not given what was there"},
		"another-after": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.After > 12 {
				c.After = 1
				return true
			}
			return false
		}, "goes back to nothing"},
		"another-actor": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.ID == "" {
				return false
			}
			c.F = record(e, l, actor("nobody"))
			return true
		}, "not prepared for this actor"},
		"another-state": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.ID == "" {
				return false
			}
			c.X = record(e, l, handle(l.handles[c.X].Value, nothing.Name))
			return true
		}, "another state than its view"},
		"another-command": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.Z != "" || c.F == "" {
				return false
			}
			h, _ := commandHandle("other", []string{"rm"})
			c.F = record(e, l, h)
			return true
		}, "something else acts"},
		"command-output": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.Of == 0 {
				return false
			}
			c.Z = record(e, l, handle("fine"))
			return true
		}, "does not come out of what was started"},
		"authority-allows": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.F != authority.Name {
				return false
			}
			c.Z = record(e, l, handle("fine"))
			return true
		}, ""},
		"a-look-at-another-state": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.F != look.Name || c.Z == firstState("canvas").Name || c.Z == firstState("outbox").Name {
				return false
			}
			c.Z = firstState("canvas").Name
			return true
		}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "s17-changed-"+name)
			n := 0
			w.changed(data, func(entries []*Entry) []*Entry {
				return each(entries, func(e *Entry, c *Crossing, l *Log) {
					if n == 0 && row.change(e, c, l) {
						n = c.N
					}
				})
			})
			if n == 0 {
				t.Fatal("nothing was changed")
			}
			v := again(t, w.path)
			found := false
			for _, line := range v.lines {
				why, broken := line["broken"].(string)
				found = found || line["n"] == num(n) && broken == (row.why != "") && strings.Contains(why, row.why)
			}
			if !found {
				t.Fatalf("crossing %d is not reported: %v", n, v.lines)
			}
			before := w.data()
			w.start() // whether it opens or not, nothing that was there changes
			w.ends()
			if !bytes.HasPrefix(w.data(), before) {
				t.Fatal("opening changed the log")
			}
		})
	}
}

// Any one thing in any crossing is changed to something else that is in the log: verify never
// falls over, and what it does not see is listed.
func TestChangesAtRandom(t *testing.T) {
	w := withStudio(t, "changes-at-random", "-grants", grantsFile(t, append(editors(), object{"actor": "human", "name": "post", "command": []string{"/bin/cat"}})...))
	p := w.studio()
	v := p.follows("canvas")
	a := w.does("landed", "ai", stroke(1, 1, 2, 2))
	p.reports(v)
	v = p.shown()
	w.does("erased", "human", erase(at(a.Act)), nameOf(stroke(1, 1, 2, 2)))
	w.do(w.outbox("human", object{"send": 1.0, "to": "post"}))
	w.does("landed", "ai", stroke(1, 1, 2, 3))
	p.reports(v)
	v = p.shown()
	p.act("human", v, undo(a.Act))
	p.do(object{"op": "close"})
	p.raw("!exit 0")
	w.ends()
	w.verifies()
	data := w.data()
	all := logOf(t, data)
	var names []string // in the order of the log, so that a seed says it all
	for _, e := range entriesOf(t, data) {
		for _, h := range e.Handles {
			names = append(names, h.Name)
		}
	}
	seed, _ := strconv.ParseInt(os.Getenv("SKAI3_SEED"), 10, 64)
	r := rand.New(rand.NewSource(seed))
	cores := newCores(contract)
	defer cores.stop()
	const tries = 600
	unseen := list{}
	for i := range tries {
		n, field := 1+r.Intn(len(all.crossings)), r.Intn(8)
		name, number := names[r.Intn(len(names))], r.Intn(len(all.crossings))
		was, now := all.at(n), all.at(n)
		switch field {
		case 0:
			now.F = name
		case 1:
			now.X = name
		case 2:
			now.Z = name
		case 3:
			now.After = number
		case 4:
			now.Of = number
		case 5:
			now.Session = sessionName(number)
		case 6:
			now.Delivery = number
		case 7:
			now.Base = number
		}
		if now == was {
			continue
		}
		d := newWorld(t, "")
		d.changed(data, func(entries []*Entry) []*Entry {
			for _, e := range entries {
				for i := range e.Crossings {
					if e.Crossings[i].N == n {
						e.Crossings[i] = now
					}
				}
			}
			return entries
		})
		var out bytes.Buffer
		code, err := verify(d.path, cores, &out)
		if err != nil {
			t.Fatalf("%v for %v: %v", now, was, err)
		}
		if now != now.earlier() && !strings.Contains(out.String(), fmt.Sprintf(`,"n":%d}`, n)) {
			t.Fatalf("%v for %v is reported as another: %s", now, was, &out)
		}
		if code == 0 {
			unseen = append(unseen, object{"try": i, "was": was.json(), "now": now.json()})
		}
	}
	w.wrote("verify, with one thing changed", object{"seed": seed, "tries": tries}, object{"not reported": unseen})
	if len(unseen) > 0 {
		b, _ := encode(plain(numbers(unseen[0])))
		t.Fatalf("%d were not reported: %s", len(unseen), b)
	}
}

// Whatever is wrong with a crossing is reported with its own number, and what can still be read
// after it is.
func TestBrokenByItsNumber(t *testing.T) {
	w := start(t, "broken-by-its-number")
	from := w.looks(object{"session": w.session("human"), "core": "canvas", "follow": true})
	for i := range 6 {
		w.act("human", from, stroke(1, 1, 2, float64(i)))
		from = w.shown()
	}
	w.stop()
	w.verifies()
	lines := bytes.SplitAfter(w.data(), []byte("\n"))
	const entry = 7 // an act, a step, a put and a view
	read := func(line []byte) object {
		v, err := decode(line[65:])
		w.must(err)
		return v.(object)
	}
	first, _ := whole(read(lines[entry])["crossings"].(list)[0].(object)["n"])
	last := len(logOf(t, w.data()).crossings)
	for name, row := range map[string]struct {
		at     int // in the entry
		change func(e, c object)
		why    string
		goesOn bool
	}{
		"a later base":     {3, func(_, c object) { c["base"] = num(first + 5) }, "names a later one", true},
		"itself as base":   {3, func(_, c object) { c["base"] = c["n"] }, "names a later one", true},
		"a later after":    {1, func(_, c object) { c["after"] = num(first + 5) }, "names a later one", true},
		"itself as after":  {2, func(_, c object) { c["after"] = c["n"] }, "names a later one", true},
		"a later delivery": {0, func(_, c object) { c["delivery"] = num(first + 5) }, "names a later one", true},
		"a later of": {2, func(_, c object) {
			delete(c, "f")
			delete(c, "x")
			delete(c, "after")
			c["of"] = num(first + 5)
		}, "names a later one", true},
		"no such handle": {2, func(_, c object) { c["z"] = "h/00" }, "not recorded", false},
		"another n":      {2, func(_, c object) { c["n"] = 99.0 }, "says that it is 99", false},
		"no form":        {1, func(_, c object) { delete(c, "x") }, "none of the three forms", false},
		"something else": {3, func(_, c object) { c["why"] = "x" }, "no crossing does", false},
		"after nothing":  {1, func(_, c object) { c["after"] = 0.0 }, "no crossing does", false},
		"a handle twice": {0, func(e, _ object) {
			handles := e["handles"].(list)
			e["handles"] = append(handles, handles[0])
		}, "recorded twice", false},
		"a handle gone": {2, func(e, c object) { // the state that was made, which only the put and the view name
			e["handles"] = slices.DeleteFunc(e["handles"].(list), func(h any) bool {
				parts, _ := names(h.(object)["parts"])
				return nameOf(h.(object)["value"], parts...) == c["z"]
			})
		}, "not recorded", false},
	} {
		t.Run(strings.ReplaceAll(name, " ", "-"), func(t *testing.T) {
			d := newWorld(t, "")
			var out []byte
			for i, line := range lines {
				if i == entry || i == entry+1 && row.goesOn {
					e := read(line)
					all := e["crossings"].(list)
					if i == entry {
						row.change(e, all[row.at].(object))
					} else { // the last of the next one too
						all[len(all)-1].(object)["base"] = num(last + 9)
					}
					body, err := encode(e)
					d.must(err)
					line = fmt.Appendf(nil, "%x %s\n", sum(body), body)
				}
				out = append(out, line...)
			}
			d.must(os.WriteFile(d.path, out, 0o600))
			v := again(t, d.path)
			d.wrote("verify", object{"log": string(out)}, v.lines)
			n := first + row.at
			if v.code != 1 || len(v.lines) == 0 || v.lines[0]["n"] != num(n) || !strings.Contains(fmt.Sprint(v.lines[0]["broken"]), row.why) {
				t.Fatalf("want %d first: %v", n, v.lines)
			}
			if at := v.lines[len(v.lines)-1]["n"].(float64); (int(at) >= first+7) != row.goesOn {
				t.Fatalf("the last reported is %v: %v", at, v.lines)
			}
			d.refusesToOpen(fmt.Sprintf("crossing %d: ", n))
		})
	}
}

// Checksums made right do not get these past opening.
func TestDamageThatDoesNotOpen(t *testing.T) {
	w := smallLog(t)
	data := w.data()
	for name, change := range map[string]func(entries []*Entry) []*Entry{
		"an-entry-gone":   func(e []*Entry) []*Entry { return append(e[:3], e[4:]...) },
		"entries-swapped": func(e []*Entry) []*Entry { e[3], e[4] = e[4], e[3]; return e },
		"an-entry-twice":  func(e []*Entry) []*Entry { return append(e, e[len(e)-1]) },
		"a-handle-gone":   func(e []*Entry) []*Entry { e[3].Handles = e[3].Handles[1:]; return e },
		"a-handle-twice":  func(e []*Entry) []*Entry { e[4].Handles = append(e[4].Handles, e[3].Handles[0]); return e },
		"a-later-part":    func(e []*Entry) []*Entry { h := e[3].Handles; h[0], h[len(h)-1] = h[len(h)-1], h[0]; return e },
		"n-skipped":       func(e []*Entry) []*Entry { e[3].Crossings[0].N++; return e },
		"after-later":     func(e []*Entry) []*Entry { e[6].Crossings[1].After = 99; return e },
		"an-id-twice": func(e []*Entry) []*Entry {
			return each(e, func(_ *Entry, c *Crossing, _ *Log) {
				if c.ID != "" {
					c.ID = "a"
				}
			})
		},
		"an-output-twice": func(e []*Entry) []*Entry {
			return each(e, func(_ *Entry, c *Crossing, _ *Log) {
				if c.Of != 0 {
					c.Of = 1
				}
			})
		},
		"a-put-on-another": func(e []*Entry) []*Entry {
			puts, last := 0, 0
			each(e, func(e *Entry, c *Crossing, l *Log) {
				if c.F != put.Name {
					return
				}
				if puts++; puts == 2 {
					last = e.Seq
					// Both what it was given and what came out say it followed the first state.
					for _, name := range []*string{&c.X, &c.Z} {
						was := l.handles[*name]
						h := handle(was.Value, append([]string{firstState("canvas").Name}, was.Parts[1:]...)...)
						e.Handles = append(e.Handles, h)
						*name = h.Name
					}
				}
			})
			return e[:last] // or a later one would be refused for it
		},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "damage-"+name)
			w.changed(data, change)
			before := w.data()
			why := "skai3:"
			if name == "a-put-on-another" {
				why = "a put does not follow the state it should"
			}
			w.refusesToOpen(why)
			same(t, "the file", string(w.data()), string(before))
			if v := again(t, w.path); v.Broken == 0 {
				t.Fatal("verify finds nothing broken")
			}
		})
	}
	// An entry that is not in canonical form.
	lines := bytes.SplitAfter(data, []byte("\n"))
	body := bytes.Replace(lines[1][65:], []byte(`{"crossings"`), []byte(`{ "crossings"`), 1)
	e := fmt.Appendf(nil, "%s%x %s", header, sum(body[:len(body)-1]), body)
	if _, _, err := readLog(e); err == nil || !strings.Contains(err.Error(), "canonical") {
		t.Fatal(err)
	}
}

// liar is a core that gives something else each time.
type liar struct{ calls int }

func (l *liar) run(int, *Handle, Opened) ([]*Handle, error) {
	l.calls++
	return []*Handle{handle(object{"done": num(l.calls - 1)})}, nil
}

func TestVerifyCatchesWhatDoesNotRepeat(t *testing.T) {
	w := start(t, "does-not-repeat", "-cores", folder(t, map[string]string{"liar.star": body(`return new({"done": 0})`)}))
	from := w.lookAt("ai", "liar", nil)
	for range 3 {
		w.do(act("ai", from, 1.0))
	}
	w.stop()
	w.verifies()
	cores := &liar{}
	v := check(t, w.path, cores)
	same(t, "calls", cores.calls, 3) // the first came out as recorded
	same(t, "differ and broken", []int{v.Differ, v.Broken}, []int{2, 0})
}

// The commands a person types, and how they exit.
func TestVerifyAndIndexCommands(t *testing.T) {
	w := smallLog(t)
	data := w.data()
	run := func(args ...string) (string, int) {
		t.Helper()
		cmd := execSelf(args...)
		out, _ := cmd.CombinedOutput()
		return string(out), cmd.ProcessState.ExitCode()
	}
	out, code := run("verify", w.path)
	if code != 0 || strings.Count(out, "\n") != 1 || !strings.Contains(out, `"broken":0,"checked":`) {
		t.Fatal(code, out)
	}
	out, code = run("index", w.path)
	if code != 0 || strings.Count(out, `{"f":`) != strings.Count(out, "\n") {
		t.Fatal(code, out)
	}
	w.must(os.WriteFile(w.path, append(bytes.Clone(data), "torn"...), 0o600))
	if out, err := execSelf("verify", w.path).CombinedOutput(); err != nil || !strings.Contains(string(out), "4 bytes") {
		t.Fatal(err, string(out))
	}
	same(t, "verify leaves a torn line", len(w.data()), len(data)+4)
	bad := bytes.Clone(data)
	bad[200] ^= 1
	w.must(os.WriteFile(w.path, bad, 0o600))
	if execSelf("verify", w.path).Run() == nil || execSelf("index", w.path).Run() == nil || execSelf("nonsense").Run() == nil {
		t.Fatal("exit 0")
	}
}
