package main

import (
	"bytes"
	"fmt"
	"os"
	"strings"
	"testing"

	"go.starlark.net/starlark"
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
	inShards(t, len(data), func(t *testing.T, i int) {
		flip := []byte{1, 0x20, 0x80}[i%3]
		bad := bytes.Clone(data)
		bad[i] ^= flip
		_, kept, err := readLog(bad)
		if i == len(data)-1 { // the newline: now it is a last line that was being written
			if err != nil || kept != last {
				t.Fatalf("%d, %v", kept, err)
			}
		} else if err == nil {
			t.Fatalf("byte %d changed by %x opens", i, flip)
		}
	})
	w := newWorld(t, "damaged-in-the-middle")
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
	for _, other := range []string{"hello", "hello\n", "skai3-log-v2\n", "\n"} {
		h := newWorld(t, "")
		h.must(os.WriteFile(h.path, []byte(other), 0o600))
		h.refusesToOpen("not a skai3-log-v1")
		same(t, "the file", string(h.data()), other)
	}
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
			c.Z = record(e, l, handle(object{at(4): list{nil, 0.0}}))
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
			if x := l.handles[c.X]; kind(l.handles[c.F]) == "core" && c.N > 10 {
				c.X = record(e, l, handle("step", x.Parts[0], x.Parts[1], x.Parts[2], nothing.Name))
				return true
			}
			return false
		}, "not given what was there"},
		"another-after": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.After > 6 {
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
		}, "was not shown"},
		"another-frame": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.ID == "" {
				return false
			}
			c.X = nothing.Name
			return true
		}, "was not shown"},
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
		}, "does not come out of a command"},
		"authority-allows": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.F != authority.Name {
				return false
			}
			c.Z = record(e, l, handle("fine"))
			return true
		}, "not what authority says"},
		"a-look-at-another-state": {func(e *Entry, c *Crossing, l *Log) bool {
			if c.F != look.Name || c.N < 5 {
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
			v := check(t, w.path, &Programs{})
			found := false
			for _, line := range v.lines {
				why, broken := line["broken"].(string)
				found = found || line["n"] == num(n) && broken == (row.why != "") && strings.Contains(why, row.why)
			}
			if !found {
				t.Fatalf("crossing %d is not reported: %v", n, v.lines)
			}
			before := w.data()
			w.start() // whether it opens or not, nothing changes
			w.ends()
			same(t, "the log after opening", string(w.data()), string(before))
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
		"after-later":     func(e []*Entry) []*Entry { e[3].Crossings[1].After = 99; return e },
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
			if v := check(t, w.path, &Programs{}); v.Broken == 0 {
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

// A function that says it is a core, but gives something else each time.
func TestVerifyCatchesWhatDoesNotRepeat(t *testing.T) {
	w := start(t, "does-not-repeat", "-cores", folder(t, map[string]string{"liar.star": body(`return new({"done": 0})`)}))
	frame := w.lookAt("ai", "liar", nil).State
	for range 3 {
		w.do(act("ai", "liar", frame, 1.0))
	}
	w.stop()
	w.verifies()
	l := logOf(t, w.data())
	calls := 0
	programs := &Programs{byHandle: map[string]Program{}}
	for name, h := range l.handles {
		if kind(h) == "core" {
			programs.byHandle[name] = func(starlark.Value) (starlark.Value, error) {
				calls++
				d := starlark.NewDict(1)
				d.SetKey(starlark.String("done"), starlark.MakeInt(calls-1))
				out := starlark.NewDict(2)
				out.SetKey(starlark.String("value"), d)
				out.SetKey(starlark.String("parts"), starlark.NewList(nil))
				return out, nil
			}
		}
	}
	v := check(t, w.path, programs)
	same(t, "calls", calls, 3) // the first came out as recorded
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
