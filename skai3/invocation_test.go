package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"go.starlark.net/starlark"
)

func TestWorkerRecovery(t *testing.T) {
	cores, err := readCores("")
	engineCheck(t, err)
	source := strings.Replace(cores["canvas"].str("source"), "def run(input):", `def run(input):
    points = input["parts"][3]["value"].get("points")
    if points and points[0][0] == 11:
        for i in range(10000000): pass
    if points and points[0][0] == 12:
        return done("x" * 9000000, {"*": 0}, [input["parts"][3]["handle"]])
    if points and points[0][0] == 13:
        a = [0]
        for i in range(22): a = a + a
        return done(a, {"*": 0}, [input["parts"][3]["handle"]])`, 1)
	cores["canvas"], err = coreHandle("canvas", source)
	engineCheck(t, err)
	path := filepath.Join(t.TempDir(), "drawing")
	e, err := newEngine(path, "local", cores)
	engineCheck(t, err)
	s, n, err := e.Launch("/studio")
	engineCheck(t, err)
	engineCheck(t, e.Outcome(n, 42, ""))
	_, data, err := e.Prepare(s)
	engineCheck(t, err)
	view := studioObject(t, data)
	for i, reason := range []string{"too many steps", "worker output limit", "worker memory"} {
		launch := e.v.worker.launch
		a, _, w, _, err := e.Act(s, testStroke(t, view, reason, num(i+11)), 0)
		engineCheck(t, err)
		stats := e.s.meter.last
		t.Logf("expected %s, observed %+v", reason, stats)
		answer := studioObject(t, a)
		if answer["failed"] != reason || studioObject(t, w)["state"] != view["state"] || e.v.worker.launch == launch {
			t.Fatal(string(a), string(w))
		}
		view = studioObject(t, w)
		a, _, w, _, err = e.Act(s, testStroke(t, view, "after "+reason, num(0)), 0)
		engineCheck(t, err)
		view = studioObject(t, w)
		if studioObject(t, a)["state"] == nil || len(view["history"].(list)) != i+1 {
			t.Fatal(string(a), string(w))
		}
	}
	engineCheck(t, e.Close())
	var out bytes.Buffer
	ok, err := verify(path, &Programs{}, &out)
	if !ok || err != nil {
		t.Fatal(err, out.String())
	}
	engineCheck(t, index(path, io.Discard))
	// Recompute checksums after moving a genuine stop to another invocation.
	data, err = os.ReadFile(path)
	engineCheck(t, err)
	var forged bytes.Buffer
	forged.WriteString(headerV2)
	_, err = scan(data, func(entry *Entry) error {
		for i, h := range entry.Handles {
			if h.str("failed") != "too many steps" {
				continue
			}
			wrong := handle(object{"failed": h.str("failed"), "core": h.field("core"), "input": h.field("input"), "invocation": num(1)})
			entry.Handles[i] = wrong
			for j, c := range entry.Crossings {
				if c.Z == h.Name {
					entry.Crossings[j].Z = wrong.Name
				}
			}
		}
		forged.Write(entry.line())
		return nil
	})
	engineCheck(t, err)
	if _, _, err := readLog(forged.Bytes()); err == nil {
		t.Fatal("reopened a misbound stop")
	}
	e, err = NewEngine(path, "local")
	engineCheck(t, err)
	engineCheck(t, e.Close())
}

func TestVerifierExhaustion(t *testing.T) {
	w := start(t, "worker-stop", "-cores", folder(t, map[string]string{"c.star": body("for i in range(10000000): pass")}))
	frame := w.lookAt("ai", "c", nil).State
	w.do(act("ai", "c", frame, 1.0))
	w.stop()
	var data bytes.Buffer
	data.WriteString(header)
	trap := &Programs{byHandle: map[string]Program{}}
	_, err := scan(w.data(), func(e *Entry) error {
		for i, c := range e.Crossings {
			if c.After == 0 {
				continue
			}
			trap.byHandle[c.F] = func(starlark.Value) (starlark.Value, error) { t.Fatal("historical stop rerun"); return nil, nil }
			z := handle(object{"done": true})
			e.Handles = append(e.Handles, z)
			e.Crossings[i].Z = z.Name
		}
		data.Write(e.line())
		return nil
	})
	engineCheck(t, err)
	if ok, err := verify(w.path, trap, io.Discard); !ok || err != nil {
		t.Fatal(ok, err)
	}
	path := filepath.Join(t.TempDir(), "forged")
	engineCheck(t, os.WriteFile(path, data.Bytes(), 0600))
	var out bytes.Buffer
	ok, err := verify(path, &Programs{}, &out)
	if ok || err != nil || !strings.Contains(out.String(), `"inconclusive":1`) || !strings.Contains(out.String(), `"differ":0`) {
		t.Fatal(err, out.String())
	}
}

func TestWorkerActionClock(t *testing.T) {
	source := body(`
if memory["value"] == None:
    return new({"ask": "wait"}, [new(z["value"]), new(None)])
if not memory["value"]:
    return new({"done": "resumed"})
text = "A" * 500000
for i in range(30):
    text.lower()
return new({"ask": "read"}, [new(True), new({"read": []})])`)
	flags := []string{"-cores", folder(t, map[string]string{"clock.star": source}), "-grants", grantsFile(t, object{"actor": "ai", "name": "wait", "command": []string{"/bin/sleep", "2.1"}})}
	w := start(t, "worker-action-clock", flags...)
	frame := w.lookAt("ai", "clock", nil).State
	light := w.ask(act("ai", "clock", frame, false))
	heavy := w.ask(act("ai", "clock", frame, true))
	if answer := w.wait(light); answer["done"] != "resumed" {
		t.Fatal(answer)
	}
	if answer := w.wait(heavy); answer["failed"] != "worker timeout" {
		t.Fatal(answer)
	}
	w.does("landed", "ai", stroke(1, 1, 2, 2))
	w.stop()
	l := logOf(t, w.data())
	reads := 0
	for _, c := range l.crossings {
		if c.F == read.Name {
			reads++
		}
	}
	if reads < 1 || reads >= maxAsks {
		t.Fatalf("read count %d", reads)
	}
	t.Logf("%d reads before worker timeout", reads)
	// A slower verifier can exhaust its budget on an earlier continuation.
	var out bytes.Buffer
	_, err := verify(w.path, &Programs{}, &out)
	engineCheck(t, err)
	if !strings.Contains(out.String(), `"broken":0`) || !strings.Contains(out.String(), `"differ":0`) {
		t.Fatal(out.String())
	}
}

func TestWorkerShutdown(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	e, _, _ := studioTest(t, path)
	pid := e.v.worker.pid
	if pid <= 0 {
		t.Fatal("missing worker")
	}
	engineCheck(t, syscall.Kill(pid, syscall.SIGSTOP))
	engineCheck(t, e.Close())
	if ok, err := verify(path, &Programs{}, io.Discard); !ok || err != nil {
		t.Fatal(ok, err)
	}
	l := newLog()
	engineCheck(t, readOnly(path, l.accept))
	var killed bool
	for _, c := range l.crossings {
		if c.F == killWorker.Name && l.handles[c.X].str("reason") == "shutdown" && l.result[c.N] != 0 {
			killed = true
		}
	}
	if !killed || l.v2.worker.pid != 0 {
		t.Fatal("missing shutdown evidence")
	}
}
