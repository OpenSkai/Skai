package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// What /usr/bin/env says it was given, whether the supervisor has the variable itself or not.
func TestEnvironment(t *testing.T) {
	sorted := func(text string) []string {
		lines := strings.Split(strings.TrimSpace(text), "\n")
		slices.Sort(lines)
		return lines
	}
	plain := []string{"PATH=/usr/bin:/bin", "SOME=thing with = in it", "EMPTY=", "NOT_SKAI_SUPERVISED=1", "SKAI_SUPERVISED_NOT=1", "SKAI3_TEST_CHILD=1", "SKAI3_TEST_GROUP=1"}
	for name, itself := range map[string][]string{"without": nil, "1": {"SKAI_SUPERVISED=1"}, "0": {"SKAI_SUPERVISED=0"}, "empty": {"SKAI_SUPERVISED="}} {
		t.Run(name, func(t *testing.T) {
			env := append(slices.Clone(plain), itself...)

			// Studio's stdout is the supervisor's stderr. It exits at once, so it is started four times.
			w := newWorld(t, "", "-studio", "/usr/bin/env")
			w.env = env
			w.start()
			same(t, "how it ended", w.ends(), 1)
			var said []string
			for _, line := range sorted(w.stderr.String()) {
				if !strings.HasPrefix(line, "skai3: ") {
					said = append(said, line)
				}
			}
			w.wrote("what four Studios in a row are given", env, said)
			once := append(slices.Clone(plain), "SKAI_SUPERVISED=1")
			same(t, "Studio's", said, sorted(strings.Repeat(strings.Join(once, "\n")+"\n", 1+maxRestarts)))
			same(t, "how often it was started", strings.Count(strings.Join(w.says(), " "), "start"), 1+maxRestarts)

			c := newWorld(t, "", "-grants", grantsFile(t, object{"actor": "ai", "name": "env", "command": []string{"/usr/bin/env"}}))
			c.env = env
			c.start()
			c.do(c.outbox("ai", object{"send": 1.0, "to": "env"}))
			box := c.lookAt("ai", "outbox", nil)
			answer := box.Handles[box.Places[0].handle].Value.(map[string]any)["answer"].(map[string]any)
			output := sorted(answer["output"].(string))
			c.stop()
			c.wrote("what a command is given: the variable is taken out", env, output)
			same(t, "a command's", output, sorted(strings.Join(plain, "\n")))
			inherits := exec.Command("/usr/bin/env")
			inherits.Env = env
			other, err := inherits.Output()
			c.must(err)
			c.wrote("what a command is given: only none is added", env, sorted(string(other)))

			seen := filepath.Join(t.TempDir(), "seen")
			k := newWorld(t, "")
			k.worker = "read x; /usr/bin/env > " + seen + "; exit 1"
			k.env = append(slices.Clone(env), "SKAI3_TEST_WORKER="+k.worker)
			k.start()
			k.do(act("ai", k.look("ai"), stroke(1, 1, 2, 2)))
			b, err := os.ReadFile(seen)
			k.must(err)
			k.wrote("what a worker is given, and what its shell adds", k.env, sorted(string(b)))
			if strings.Contains(string(b), "SUPERVISED") || strings.Contains(string(b), "SOME") {
				t.Fatal(fmt.Sprintf("the worker has %s", b))
			}
		})
	}
}
