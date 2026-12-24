package main

import (
	"bytes"
	"fmt"
	"os"
	"sync/atomic"
	"testing"
)

// story is everything a log can hold: looks, acts that end each way, and a command.
// It stops when the supervisor is gone, and gives the answers there were.
func story(w *world) (asked []object, answered map[string]object) {
	answered = map[string]object{}
	do := func(q object) object {
		if len(asked) != len(answered) {
			return nil
		}
		q["id"] = fmt.Sprintf("q%d", len(asked))
		asked = append(asked, q)
		w.ask(q)
		a := w.next()
		if a != nil {
			answered[q["id"].(string)] = a
		}
		return a
	}
	text := func(o object, key string) string { s, _ := o[key].(string); return s }
	number := func(o object) int { f, _ := o["act"].(float64); return int(f) }
	look := func(by, core string) string {
		return text(do(object{"op": "look", "by": by, "core": core}), "state")
	}
	h, ai, out := look("human", "canvas"), look("ai", "canvas"), look("human", "outbox")
	mark := stroke(1, 1, 2, 2)
	a := do(act("human", "canvas", h, mark))
	ai = look("ai", "canvas")
	do(act("human", "canvas", text(a, "frame"), erase(at(number(a))), nameOf(mark)))
	b := do(act("human", "outbox", out, object{"send": "x", "to": "post"}))
	lost := do(act("ai", "canvas", ai, erase(at(number(a))), nameOf(mark)))
	do(act("ai", "canvas", ai, undo(number(lost))))
	do(act("ai", "canvas", ai, undo(1)))
	do(act("human", "outbox", text(b, "frame"), object{"send": "y", "to": "nobody"}))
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

	const enough = 100 // the story is over before this step
	for _, lose := range []bool{false, true} {
		var survived atomic.Int32
		t.Run(fmt.Sprintf("lose=%v", lose), func(t *testing.T) {
			inShards(t, enough, func(t *testing.T, i int) {
				if !killedAt(t, i+1, lose) {
					survived.Add(1)
				}
			})
		})
		if n := survived.Load(); n == 0 || n > 60 {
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
	w.start(more...)
	asked, answered := story(w)
	if code := w.ends(); code == 0 {
		return false
	} else if code != -1 {
		t.Fatalf("step %d: exit %d: %s", step, code, w.stderr)
	}
	w.start()
	open := w.stats()["open"].([]any)
	for _, q := range asked {
		id := q["id"].(string)
		if q["op"] == "look" {
			if a := answered[id]; a != nil && w.do(act(q["by"].(string), q["core"].(string), a["state"].(string), nil))["error"] != nil {
				t.Fatalf("step %d: an answered look is gone", step)
			}
			continue
		}
		retried := w.do(q)
		if a := answered[id]; a != nil {
			same(t, fmt.Sprintf("step %d, a retry of %s", step, id), retried, a)
		} else if len(open) > 0 {
			same(t, fmt.Sprintf("step %d, what was interrupted", step), retried["unresolved"], open[0])
		} else if retried["act"] == nil {
			t.Fatalf("step %d: %v", step, retried)
		}
		same(t, "a retry of the retry", w.do(q), retried)
	}
	if count() > 1 {
		t.Fatalf("step %d: the command ran %d times", step, count())
	}
	before := w.look("human")
	w.restart()
	same(t, "after another restart", w.look("human"), before)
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
		for step := 1; step <= 6; step++ {
			w.must(os.WriteFile(w.path, append(bytes.Clone(good), "torn"...), 0o600))
			os.Remove(w.path + ".cut")
			w.start("-crash-at", fmt.Sprint(step), fmt.Sprintf("-lose-unsynced=%v", lose))
			same(t, "killed", w.ends(), -1)
			w.start()
			w.stop()
			cut, _ := os.ReadFile(w.path + ".cut")
			same(t, fmt.Sprintf("step %d: cut", step), string(cut), "torn")
			same(t, "log", string(w.data()), string(good))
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
			frame := ""
			for i := range 8 {
				q := object{"op": "look", "by": "human", "core": "canvas"}
				if i > 0 {
					q = act("human", "canvas", frame, stroke(0, 0, 1, float64(i)))
				}
				w.ask(q)
				a := w.next()
				if a == nil {
					break
				}
				frame = a["state"].(string)
				states = append(states, frame)
			}
			if code := w.ends(); code != 1 || !bytes.Contains(w.stderr.Bytes(), []byte("injected")) {
				t.Fatalf("exit %d: %s", code, w.stderr)
			}
			same(t, "answers", len(states), max(0, left-1))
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
