package main

import (
	"bytes"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestWorkerRPCRecovery(t *testing.T) {
	var w Worker
	defer w.Close()
	src, err := os.ReadFile("cores/canvas.star")
	if err != nil {
		t.Fatal(err)
	}
	canvas, _ := coreHandle("canvas", string(src))
	a, state := actor("ai"), firstState("canvas")
	stroke := func(x any) Opened {
		mark := handle(object{"points": list{list{x, 1.0}, list{2.0, 3.0}}, "size": 1.0, "color": "#aaccff"})
		return Opened{handle("step", nothing.Name, a.Name, state.Name, mark.Name), []*Handle{nothing, a, state, mark}}
	}
	for _, test := range []struct{ name, code, want string }{
		{"shared", "x = [0]\nfor i in range(22): x = [x,x]\nreturn new({'done':x})", ""},
		{"steps", "for i in range(10000000): pass", "too many steps"},
		{"text", "return new({'done':'x' * 9000000})", "worker output limit"},
		{"escaped", "return new({'done':'\\n' * 4194304})", "worker output limit"},
		{"deep", "x = []\nfor i in range(100): x = [x]\nreturn new({'done':x})", "worker output too deep"},
		{"death", "return new({'done':0})", "worker died"},
		{"deadline", "return new({'done':0})", "worker timeout"},
		{"input", "return new({'done':0})", "worker input limit"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if err := w.Start(); err != nil {
				t.Fatal(err)
			}
			old := w.cmd.Process.Pid
			budget := 2 * time.Second
			input := stroke(nil)
			switch test.name {
			case "death":
				if err := w.cmd.Process.Kill(); err != nil {
					t.Fatal(err)
				}
			case "deadline":
				budget = 0
			case "input":
				input = Opened{x: handle(strings.Repeat("\n", workerFrameLimit/2))}
			}
			core, _ := coreHandle("bad", body(test.code))
			made, stats, err := w.Call(core, input, budget)
			t.Logf("stop %+v", stats)
			if err != nil || len(made) != 1 || made[0].str("failed") != stats.Stop || w.cmd != nil {
				t.Fatal(err, made)
			}
			if test.name == "shared" {
				var usage syscall.Rusage
				if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
					t.Fatal(err)
				}
				t.Logf("supervisor ru_maxrss %d (bytes on macOS)", usage.Maxrss)
				if stats.Stop != "worker memory" || stats.PeakRSS <= workerRSSLimit {
					t.Fatal(stats)
				}
			} else if stats.Stop != test.want {
				t.Fatal(stats)
			}
			made, stats, err = w.Call(canvas, stroke(0.0), 2*time.Second)
			t.Logf("next stroke %+v", stats)
			if err != nil || stats.Stop != "" || w.cmd.Process.Pid == old || len(made) != 1 || made[0].field("put") == nil {
				t.Fatal(err, made)
			}
			made, stats, err = w.Call(canvas, stroke(nil), 2*time.Second)
			if err != nil || stats.Stop != "" || stats.Replacement != 0 || len(made) != 1 || !bytes.Contains(made[0].text, []byte("two numbers")) {
				t.Fatal(err, made)
			}
		})
	}
}

func TestWorkerFraming(t *testing.T) {
	for _, b := range [][]byte{{'R', 0xff, 0xff, 0xff, 0xff}, {'R', 0, 128, 0, 0}, {'X', 0, 0, 0, 1}, {'R', 0, 0, 0, 2, '['}} {
		_, _, err := readWorkerFrame(bytes.NewReader(b), "R")
		if err == nil || len(b) == 5 && err != errWorkerLimit {
			t.Fatal("did not reject at expected boundary", b, err)
		}
	}
	for _, n := range []int{workerDepth, workerDepth + 1} {
		b := []byte(strings.Repeat("[", n) + `"[[[[\\\""` + strings.Repeat("]", n))
		if workerDepthOK(b) != (n == workerDepth) {
			t.Fatal(n)
		}
	}
}

// A live worker that never reads must not hold up the next caller forever,
// even with the supervisor blocked in a write larger than pipe capacity.
func TestWorkerQueueAndDeadline(t *testing.T) {
	var w Worker
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}
	core, _ := coreHandle("stuck", "def run(input): return {'value':{'done':1},'parts':[]}")
	if _, stats, err := w.Call(core, Opened{x: nothing}, 2*time.Second); err != nil || stats.Stop != "" {
		w.Close()
		t.Fatal(stats, err)
	}
	if err := w.cmd.Process.Signal(syscall.SIGSTOP); err != nil {
		w.Close()
		t.Fatal(err)
	}
	input := Opened{x: handle(strings.Repeat("x", 1<<20))}
	done := make(chan WorkerStats, 1)
	go func() {
		_, stats, err := w.Call(core, input, 2*time.Second)
		if err != nil {
			t.Error(err)
		}
		done <- stats
	}()
	for w.mu.TryLock() {
		w.mu.Unlock()
		select {
		case first := <-done:
			t.Fatalf("worker stopped before queuing: %+v", first)
		case <-time.After(time.Millisecond):
		}
	}
	made, next, err := w.Call(core, Opened{x: nothing}, time.Second)
	first := <-done
	if closeErr := w.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	t.Logf("stalled %+v; queued %+v", first, next)
	if first.Stop != "worker timeout" || first.Execution < 2*time.Second || first.Execution > 3*time.Second || next.Queue < time.Second || next.Execution >= time.Second || next.Stop != "" || len(made) != 1 || made[0].field("done") != 1.0 || err != nil {
		t.Fatal(err, made)
	}
}

func TestWorkerStalledClose(t *testing.T) {
	var w Worker
	if err := w.Start(); err != nil {
		t.Fatal(err)
	}
	if err := w.cmd.Process.Signal(syscall.SIGSTOP); err != nil {
		w.Close()
		t.Fatal(err)
	}
	var events []string
	w.Before = func(op string, pid int) error { events = append(events, op+" "+w.Reason); return nil }
	w.After = func(op string, pid int, failure string) error {
		events = append(events, "after "+op+failure)
		return nil
	}
	w.Exited = func(pid, code int) error {
		if code != -1 {
			t.Errorf("exit code %d", code)
		}
		events = append(events, "exit")
		return nil
	}
	start := time.Now()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second || strings.Join(events, ",") != "kill shutdown,after kill,exit" {
		t.Fatal(elapsed, events)
	}
}
