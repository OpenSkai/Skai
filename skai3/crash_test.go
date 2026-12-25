package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
)

// story is everything a log can hold: sessions, views, reports, acts that end each way, and
// a command. It stops when the supervisor is gone, and gives the answers there were.
func story(w *world) (asked []object, answered map[string]object) {
	answered = map[string]object{}
	do := func(q object) object {
		if len(asked) != len(answered) {
			return object{}
		}
		q["id"] = fmt.Sprintf("q%d", len(asked))
		asked = append(asked, q)
		w.ask(q)
		a := w.next()
		if a == nil {
			return object{}
		}
		answered[q["id"].(string)] = a
		return a
	}
	number := func(o object) int { f, _ := o["act"].(float64); return int(f) }
	look := func(session any, core string, follow bool) view {
		v := view{Core: core}
		b, _ := json.Marshal(do(object{"op": "look", "session": session, "core": core, "follow": follow}))
		w.must(json.Unmarshal(b, &v))
		return v
	}
	human := do(object{"op": "open", "by": "human"})["session"]
	ai := do(object{"op": "open", "by": "ai"})["session"]
	h, a, out := look(human, "canvas", true), look(ai, "canvas", false), look(human, "outbox", false)
	mark := stroke(1, 1, 2, 2)
	first := number(do(act("human", h, mark)))
	h, a = look(human, "canvas", false), look(ai, "canvas", true)
	w.raw(fmt.Sprintf(`{"op":"installed","session":"%v","view":%d}`, ai, a.View))
	do(act("human", h, erase(at(first)), nameOf(mark)))
	do(act("human", out, object{"send": "x", "to": "post"}))
	lost := number(do(act("ai", a, erase(at(first)), nameOf(mark))))
	do(act("ai", a, undo(lost)))
	do(act("ai", a, undo(1)))
	do(act("human", out, object{"send": "y", "to": "nobody"}))
	return asked, answered
}

func TestS13KilledAtEveryStep(t *testing.T) {
	flags, _ := runs(t, "human", "")
	whole := newWorld(t, "s13-the-whole-story", flags...)
	whole.start()
	story(whole)
	whole.stop()
	full := whole.verifies()
	same(t, "open", len(full.Open), 0)

	const enough = 160 // the story is over before this step
	for _, lose := range []bool{false, true} {
		var survived atomic.Int32
		t.Run(fmt.Sprintf("lose=%v", lose), func(t *testing.T) {
			inShards(t, enough, func(t *testing.T, i int) {
				if !killedAt(t, i+1, lose) {
					survived.Add(1)
				}
			})
		})
		if n := survived.Load(); n == 0 || n > 70 {
			t.Fatalf("%d of %d steps were never reached", n, enough)
		} else {
			t.Logf("lose=%v: killed at each of %d steps", lose, enough-n)
		}
	}
}

// killedAt kills one story at a step, opens it again, and says whether it was killed at all.
func killedAt(t *testing.T, step int, lose bool) bool {
	flags, count := runs(t, "human", "")
	name := ""
	if step == 40 {
		name = fmt.Sprintf("s13-killed-at-step-40-lose-%v", lose)
	}
	w := newWorld(t, name, flags...)
	more := []string{"-crash-at", fmt.Sprint(step)}
	if lose {
		more = append(more, "-lose-unsynced")
	}
	w.quiet = true
	w.start(more...)
	asked, answered := story(w)
	if code := w.ends(); code == 0 {
		return false
	} else if code != -1 {
		t.Fatalf("step %d: exit %d: %s", step, code, w.stderr)
	}
	w.start()
	open := w.stats()["open"].([]any)
	l := logOf(t, w.data())
	retries := object{}
	for _, q := range asked {
		id := q["id"].(string)
		a := answered[id]
		if q["op"] != "act" {
			if a == nil {
				continue
			}
			view, _ := a["view"].(float64)
			if l.sessions[a["session"].(string)] == nil || q["op"] == "look" && l.views[int(view)] == nil {
				t.Fatalf("step %d: what was answered is gone: %v", step, a)
			}
			continue
		}
		w.session(q["by"].(string))
		retried := w.do(q)
		if a := answered[id]; a != nil {
			same(t, fmt.Sprintf("step %d, a retry of %s", step, id), retried, a)
		} else if len(open) > 0 {
			same(t, fmt.Sprintf("step %d, what was interrupted", step), retried["unresolved"], open[0])
		} else if retried["act"] == nil {
			t.Fatalf("step %d: %v", step, retried)
		}
		same(t, "a retry of the retry", w.do(q), retried)
		retries[id] = retried
	}
	w.quiet = false
	w.wrote("a story, killed at a step, opened again, and each act sent again", object{"step": step, "lose what was not synced": lose, "asked": asked},
		object{"answered before": answered, "open after": open, "answered to a retry": retries, "the command ran": count()})
	w.quiet = true
	if count() > 1 {
		t.Fatalf("step %d: the command ran %d times", step, count())
	}
	before := w.look("human")
	w.restart()
	same(t, "after another restart", w.look("human").shows(), before.shows())
	w.stop()
	if v := w.verifies(); len(v.Open) != len(open) {
		t.Fatalf("step %d: open %v, then %v", step, open, v.Open)
	}
	return true
}

// Killed while a torn line is put aside, it is put aside again.
func TestKilledWhileOpening(t *testing.T) {
	w := start(t, "killed-while-opening")
	w.does("landed", "human", stroke(1, 1, 2, 2))
	w.stop()
	good := w.data()
	for _, lose := range []bool{false, true} {
		for step := 1; step <= 10; step++ {
			w.must(os.WriteFile(w.path, append(bytes.Clone(good), "torn"...), 0o600))
			os.Remove(w.path + ".cut")
			w.start("-crash-at", fmt.Sprint(step), fmt.Sprintf("-lose-unsynced=%v", lose))
			same(t, "killed", w.ends(), -1)
			w.start()
			w.stop()
			cut, _ := os.ReadFile(w.path + ".cut")
			same(t, fmt.Sprintf("step %d: cut", step), string(cut), "torn")
			if !bytes.HasPrefix(w.data(), good) || len(entriesOf(t, w.data())) < len(entriesOf(t, good))+1 {
				t.Fatalf("step %d: what was good changed", step)
			}
		}
	}
}

// A failed write or sync ends the process, and nothing it would have answered was answered.
func TestFailedDisk(t *testing.T) {
	for _, op := range []string{"write", "sync"} {
		for left := range 6 {
			w := newWorld(t, "")
			w.fail = fmt.Sprintf("%s:%d", op, left)
			w.start()
			var states []string
			answers := 0
			ask := func(q object) object {
				w.ask(q)
				a := w.next()
				if a != nil {
					answers++
				}
				return a
			}
			if a := ask(object{"op": "open", "by": "human"}); a != nil {
				if a = ask(object{"op": "look", "session": a["session"], "core": "canvas"}); a != nil {
					v := viewOf(t, a)
					for i := range 8 {
						if a = ask(act("human", v, stroke(0, 0, 1, float64(i)))); a == nil {
							break
						}
						states = append(states, a["state"].(string))
					}
				}
			}
			if code := w.ends(); code != 1 || !strings.Contains(w.stderr.String(), "injected") {
				t.Fatalf("exit %d: %s", code, w.stderr)
			}
			same(t, "answers", answers, max(0, left-2)) // after the header and the boot
			w.fail = ""
			w.start()
			for _, s := range states {
				w.lookAt("human", "canvas", s)
			}
			w.stop()
			w.verifies()
		}
	}
}
