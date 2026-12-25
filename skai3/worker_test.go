package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// otherWorker makes a supervisor under test use a shell script as its worker.
func otherWorker(script string) {
	if script != "" {
		workerCommand = func() (*exec.Cmd, error) { return exec.Command("/bin/sh", "-c", script), nil }
	}
}

// greedy are cores that want too much, and what stops them.
var greedy = map[string]struct{ source, stopped string }{
	"doubles":        {body("l = [1]\nfor i in range(22): l = l + l\nreturn new({\"done\": 1, \"put\": {\"a\": 0}}, [new(l)])"), "size"},
	"doubles-itself": {body("l = [1]\nfor i in range(22): l = [l, l]\nreturn new({\"done\": 1, \"put\": {\"a\": 0}}, [new(l)])"), "memory"},
	"doubles-more":   {body("l = [1]\nfor i in range(40): l = l + l\nreturn new({\"done\": 1})"), "memory"},
	"doubles-a-text": {body("l = [\"x\" * (1 << 20)]\nfor i in range(40): l.append(l[-1] + l[-1])\nreturn new({\"done\": 1})"), "memory"},
	"a-text-at-once": {body("return new({\"done\": len(\"x\" * (1 << 30 - 1))})"), "memory"},
	"all-its-steps":  {body("l = list(range(20000))\nfor i in range(90): sorted(l, reverse = True)\nreturn new({\"ask\": \"read\"}, [new(1), new({\"read\": []})])"), "time"},
	"one-long-step":  {body("l = list(range(200000))\nfor i in range(100000): l = sorted(l, reverse = True)\nreturn new({\"done\": 1})"), "time"},
	"five-megabytes": {body(`return new({"done": 1, "put": {"a": 0}}, [new("x" * 5000000)])`), "size"},
}

func TestS28WantsTooMuch(t *testing.T) {
	files := map[string]string{}
	for name, row := range greedy {
		files[name+".star"] = row.source
	}
	w := start(t, "s28-wants-too-much", "-cores", folder(t, files))
	for name := range greedy {
		q := act("ai", w.lookAt("ai", name, nil), 1.0)
		begin := time.Now()
		a := w.do(q)
		if took := time.Since(begin); took > 3*time.Second {
			t.Fatalf("%s held everybody up for %v", name, took)
		}
		if a["failed"] == nil {
			t.Fatalf("%s: %v", name, a)
		}
		same(t, "a retry", w.do(q), a)
		w.does("landed", "human", stroke(1, 1, 2, 2))
	}
	w.stop()
	l := logOf(t, w.data())
	found := object{}
	for _, c := range l.crossings {
		if c.Of == 0 && c.Z != "" && kind(l.handles[c.F]) == "core" {
			if which, is := stoppedBy(l.handles[c.Z]); is {
				found[l.handles[c.F].str("core")] = which
			}
		}
	}
	w.wrote("which core was stopped, and by what", w.kept, found)
	for name, row := range greedy {
		if found[name] != row.stopped {
			t.Errorf("%s was stopped by %v", name, found[name])
		}
	}
	v := w.verifies()
	same(t, "stopped", v.Stopped, len(greedy))
	// One spends its two seconds over many steps. If the machine is slower now, a step that came out
	// is stopped by time, and verify has to say so. Of nothing else can that be said.
	code := 0
	for _, line := range v.lines {
		code = 2
		n, _ := whole(line["n"])
		if core := l.handles[l.at(n).F].str("core"); core != "all-its-steps" || line["inconclusive"] != "time" {
			t.Errorf("of %s: %v", core, line)
		}
	}
	same(t, "the code", v.code, code)
}

// What one action used of the time does not count for the next, but its steps count together.
func TestTimeOfAnAction(t *testing.T) {
	steps := func(n int) string {
		return body(fmt.Sprintf(`
n = 0 if memory["value"] == None else memory["value"]
if n == %d: return new({"done": n})
l = list(range(60000))
for i in range(6): sorted(l, reverse = True)
return new({"ask": "read"}, [new(n + 1), new({"read": []})])`, n))
	}
	w := start(t, "time-of-an-action", "-cores", folder(t, map[string]string{"few.star": steps(1), "many.star": steps(90)}), "-test-time", "500ms")
	w.quiet = true
	for range 40 {
		if a := w.do(act("ai", w.lookAt("ai", "few", nil), 1.0)); a["failed"] != nil {
			t.Fatal(a)
		}
	}
	w.quiet = false
	a := w.do(act("ai", w.lookAt("ai", "many", nil), 1.0))
	if why, _ := a["failed"].(string); !strings.Contains(why, "500ms") {
		t.Fatal(a)
	}
}

// A command takes longer than a core may, and that does not count.
func TestTimeOfACommand(t *testing.T) {
	row := object{"actor": "ai", "name": "slow", "command": []string{"/bin/sleep", "0.6"}}
	w := start(t, "time-of-a-command", "-grants", grantsFile(t, row), "-test-time", "300ms")
	r := into[result](t, w.do(w.outbox("ai", object{"send": 1.0, "to": "slow"})))
	if r.State == "" {
		t.Fatalf("%+v", r)
	}
	w.stop()
	w.verifies()
}

// What is left over from one action is not what stops the next.
func TestMemoryOfTheNextAction(t *testing.T) {
	big := body("l = [0] * (3 << 20)\nreturn new({\"done\": len(l)})")
	kept := "KEPT = [0] * (3 << 20)\n" + big
	w := start(t, "memory-of-the-next-action", "-cores", folder(t, map[string]string{"a.star": big, "b.star": kept, "c.star": kept + "#", "d.star": kept + "##"}))
	for range 4 {
		for _, core := range []string{"a", "b", "c", "d", "canvas"} {
			if a := w.do(act("ai", w.lookAt("ai", core, nil), stroke(1, 1, 2, 2))); a["failed"] != nil {
				t.Fatalf("%s: %v", core, a)
			}
		}
	}
}

// Workers that do not do what they should.
func TestBadWorkers(t *testing.T) {
	for name, row := range map[string]struct{ script, stopped string }{
		"exits":        {"read x; exit 3", "exit"},
		"is-killed":    {"read x; kill -9 $$", "exit"},
		"says-nothing": {"read x; read y", "time"},
		"nonsense":     {"read x; echo nonsense; read y", "exit"},
		"no-handles":   {"read x; echo '[]'; read y", "exit"},
		"an-odd-part":  {`read x; echo '[{"parts":["h/00"],"value":{"done":1}}]'; read y`, "exit"},
		"goes-on":      {"read x; exec /bin/dd if=/dev/zero bs=1m count=8 2>/dev/null", "size"},
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t, "worker-"+name, "-test-time", "400ms")
			w.worker = row.script
			w.start()
			if a := w.do(act("ai", w.look("ai"), stroke(1, 1, 2, 2))); a["failed"] == nil {
				t.Fatal(a)
			}
			w.stop()
			w.worker = ""
			w.start()
			w.does("landed", "ai", stroke(1, 1, 2, 2)) // the next is as if nothing had been
			w.stop()
			v := w.verifies()
			same(t, "stopped", v.Stopped, 1)
			l := logOf(t, w.data())
			for _, c := range l.crossings {
				if c.Z != "" && l.handles[c.Z].str("stopped") != "" {
					same(t, "by what", l.handles[c.Z].str("stopped"), row.stopped)
				}
			}
		})
	}
}

// A core that came out once and is stopped now says nothing about the log.
func TestInconclusive(t *testing.T) {
	slow := body("l = list(range(100000))\nfor i in range(60): l = sorted(l, reverse = True)\nreturn new({\"done\": 1})")
	w := start(t, "inconclusive", "-cores", folder(t, map[string]string{"slow.star": slow}))
	w.do(act("ai", w.lookAt("ai", "slow", nil), 1.0))
	w.does("landed", "ai", stroke(1, 1, 2, 2))
	w.stop()
	w.verifies()
	cores := newCores(limits{time: 20 * time.Millisecond, memory: contract.memory})
	defer cores.stop()
	v := check(t, w.path, cores)
	w.wrote("verify, if an action may use 20 ms", w.kept, object{"lines": v.lines, "code": v.code})
	if v.Inconclusive == 0 || v.code != 2 || v.lines[0]["inconclusive"] != "time" {
		t.Fatalf("%+v", v)
	}
}

// The worker has no environment, no other files, and goes when the supervisor does.
func TestWorkerHasNothing(t *testing.T) {
	seen := filepath.Join(t.TempDir(), "seen")
	w := newWorld(t, "")
	w.worker = "read x; { /usr/bin/env; /bin/pwd; for i in 3 4 5 6 7 8 9; do [ -e /dev/fd/$i ] && echo fd $i; done; } > " + seen + "; exit 1"
	w.start()
	w.do(act("ai", w.look("ai"), stroke(1, 1, 2, 2)))
	b, err := os.ReadFile(seen)
	w.must(err)
	w.wrote("what a worker finds: env, its folder, open files", nil, string(b))
	for _, line := range strings.Split(strings.TrimSpace(string(b)), "\n") {
		// A shell sets these itself.
		if line != "/" && !strings.HasPrefix(line, "PWD=") && !strings.HasPrefix(line, "SHLVL=") && !strings.HasPrefix(line, "_=") {
			t.Errorf("the worker has %q", line)
		}
	}
}
