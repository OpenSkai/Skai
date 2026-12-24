package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	skai "skai/v4"
)

// The test binary doubles as the executable, so every test here drives a real
// supervisor process through its public interface.
func TestMain(m *testing.M) {
	if os.Getenv("SKAI_TEST_CHILD") == "" {
		os.Exit(m.Run())
	}
	if spec := os.Getenv("SKAI_TEST_FAIL"); spec != "" {
		op, n, _ := strings.Cut(spec, ":")
		left, _ := strconv.Atoi(n)
		wrapJournal = func(f skai.File) skai.File { return &failing{f, op, left} }
	}
	main()
}

// failing passes left operations of one kind through, then fails them.
type failing struct {
	skai.File
	op   string
	left int
}

func (f *failing) spent(op string) bool {
	if f.op != op {
		return false
	}
	f.left--
	return f.left < 0
}

func (f *failing) Write(b []byte) (int, error) {
	if f.spent("write") {
		n, _ := f.File.Write(b[:len(b)/2]) // a full disk leaves half a record
		return n, errors.New("injected write failure")
	}
	return f.File.Write(b)
}

func (f *failing) Sync() error {
	if f.spent("sync") {
		return errors.New("injected sync failure")
	}
	return f.File.Sync()
}

type object = map[string]any

type request struct {
	ID   string `json:"id"`
	Op   string `json:"op"`
	Args any    `json:"args,omitempty"`
}

type reply struct {
	ID    string
	Op    string
	Saved bool
	Args  struct {
		Handle     string
		Definition struct {
			Producer     string
			Dependencies []string
			Output       string
		}
		Value object
	}
}

func (r *reply) status() any { return r.Args.Value["status"] }

func uuid() string {
	var b [16]byte
	rand.Read(b[:])
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

func ask(op string, args any) request { return request{uuid(), op, args} }
func mount(name, program string) request {
	return ask("mount", object{"name": name, "program": program})
}
func dispatch(target, op string, args any) request {
	return ask("dispatch", object{"target": target, "op": op, "args": args})
}
func stroke(size int) request {
	return dispatch("p", "stroke/create", object{"color": "#2159b3", "size": size, "points": [][]float64{{1, 2}, {1.1, 2}}})
}

type project struct {
	t                      testing.TB
	dir, journal, programs string
}

func newProject(t testing.TB) project {
	d := t.TempDir()
	return project{t, filepath.Join(d, "project"), filepath.Join(d, "state", "journal"), "../../programs"}
}

type child struct {
	t      testing.TB
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
	stderr bytes.Buffer
	early  []*reply
}

func (p project) start(env string, flags ...string) *child {
	p.t.Helper()
	args := append([]string{"-project", p.dir, "-journal", p.journal, "-programs", p.programs}, flags...)
	c := &child{t: p.t, cmd: exec.Command(os.Args[0], args...)}
	c.cmd.Env = append(os.Environ(), "SKAI_TEST_CHILD=1", "SKAI_TEST_FAIL="+env)
	c.cmd.Stderr = &c.stderr
	c.cmd.WaitDelay = 5 * time.Second // a leaked program would hold stderr open
	c.in, _ = c.cmd.StdinPipe()
	out, _ := c.cmd.StdoutPipe()
	c.out = bufio.NewReader(out)
	if err := c.cmd.Start(); err != nil {
		p.t.Fatal(err)
	}
	p.t.Cleanup(func() { c.cmd.Process.Kill() })
	return c
}

func (c *child) send(q request) {
	b, _ := json.Marshal(q)
	c.line(string(b))
}
func (c *child) line(s string) { io.WriteString(c.in, s+"\n") }

// next returns nil once the supervisor is gone.
func (c *child) next() *reply {
	c.t.Helper()
	b, err := c.out.ReadBytes('\n')
	if err != nil {
		return nil
	}
	r := new(reply)
	if err := json.Unmarshal(b, r); err != nil {
		c.t.Fatalf("bad reply %q: %v", b, err)
	}
	if r.Args.Handle == "" || r.Args.Definition.Output == "" || r.Args.Definition.Producer == "" || r.Args.Definition.Dependencies == nil {
		c.t.Fatalf("incomplete reply %s", b)
	}
	return r
}

func (c *child) await(id string) *reply {
	c.t.Helper()
	for i, r := range c.early {
		if r.ID == id {
			c.early = append(c.early[:i:i], c.early[i+1:]...)
			return r
		}
	}
	for {
		r := c.next()
		if r == nil || r.ID == id {
			return r
		}
		c.early = append(c.early, r)
	}
}

func (c *child) try(q request) *reply {
	c.t.Helper()
	c.send(q)
	return c.await(q.ID)
}

func (c *child) do(q request) *reply {
	c.t.Helper()
	r := c.try(q)
	if r == nil {
		c.cmd.Wait()
		c.t.Fatalf("no reply to %+v: %s", q, c.stderr.String())
	}
	if r.Op != q.Op {
		c.t.Fatalf("op %q echoed as %q", q.Op, r.Op)
	}
	return r
}

// want checks a status and then alternating keys and values.
func (c *child) want(q request, status string, pairs ...any) *reply {
	c.t.Helper()
	r := c.do(q)
	check(c.t, r, status, pairs...)
	return r
}

func check(t testing.TB, r *reply, status string, pairs ...any) {
	t.Helper()
	if r.status() != status {
		t.Fatalf("want %s, got %v", status, r.Args.Value)
	}
	for i := 0; i < len(pairs); i += 2 {
		if got := r.Args.Value[pairs[i].(string)]; fmt.Sprint(got) != fmt.Sprint(pairs[i+1]) {
			t.Fatalf("want %v=%v, got %v", pairs[i], pairs[i+1], r.Args.Value)
		}
	}
}

func (c *child) close() {
	c.t.Helper()
	c.in.Close()
	if r := c.next(); r != nil {
		c.t.Fatalf("unexpected reply %+v", r)
	}
	if err := c.cmd.Wait(); err != nil {
		c.t.Fatalf("close: %v: %s", err, c.stderr.String())
	}
}

func (c *child) killed() bool {
	c.in.Close()
	for c.next() != nil {
	}
	var exit *exec.ExitError
	err := c.cmd.Wait()
	return errors.As(err, &exit) && exit.Sys().(syscall.WaitStatus).Signal() == syscall.SIGKILL
}

func (c *child) refuses(reason string) {
	c.t.Helper()
	c.in.Close()
	if r := c.next(); r != nil {
		c.t.Fatalf("replied %+v", r)
	}
	if err := c.cmd.Wait(); err == nil || !strings.Contains(c.stderr.String(), reason) {
		c.t.Fatalf("want failure about %q, got %v: %s", reason, err, c.stderr.String())
	}
}

type copied struct {
	Instance, Program string
	Revision          int
	Changes           []object
}

func (p project) copy(name string) copied {
	p.t.Helper()
	raw, err := os.ReadFile(filepath.Join(p.dir, name+".skai.json"))
	var c copied
	if err == nil {
		err = json.Unmarshal(raw, &c)
	}
	if err != nil || c.Revision != len(c.Changes) {
		p.t.Fatalf("bad copy of %s: %s (%v)", name, raw, err)
	}
	return c
}

func (p project) read() []byte {
	b, err := os.ReadFile(p.journal)
	if err != nil {
		p.t.Fatal(err)
	}
	return b
}

func (p project) stats(c *child, path string) (s struct{ Syncs, Flushed_bytes, Steps int }) {
	p.t.Helper()
	c.close()
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &s)
	}
	if err != nil {
		p.t.Fatal(err)
	}
	return s
}

func TestHostInterface(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	c := p.start("")
	found := fmt.Sprint(c.do(ask("search", nil)).Args.Value["programs"])
	for _, name := range []string{"pencils", "counter", "human", "think"} {
		if !strings.Contains(found, name) {
			t.Fatal(found)
		}
	}
	denied := []request{
		stroke(1), // not mounted yet
		ask("nonsense", nil),
		ask("mount", object{"name": "../p", "program": "pencils"}),
		ask("mount", object{"name": "p", "program": "missing"}),
		ask("mount", object{"name": "p", "program": "storage"}),
		ask("unmount", object{"name": "p"}),
		ask("dispatch", nil),
		{ID: uuid()},
	}
	for _, q := range denied {
		c.want(q, "denied")
	}
	c.want(mount("p", "pencils"), "mounted", "revision", 0, "copy", "ok")
	c.want(mount("p", "counter"), "denied")
	c.want(mount("P", "pencils"), "denied")
	c.want(dispatch("p", "other", nil), "denied")
	c.want(dispatch("p", "persist", nil), "denied")
	c.want(stroke(0), "failed")
	c.want(denied[0], "denied") // the first answer was final

	first := stroke(1)
	a := c.want(first, "committed", "revision", 1)
	b := c.want(stroke(1), "committed", "revision", 2)
	if !a.Saved || !b.Saved {
		t.Fatal("a stroke must be saved")
	}
	if again := c.do(first); !reflect.DeepEqual(a, again) {
		t.Fatalf("%+v then %+v", a, again)
	}
	first.Args = object{}
	c.want(first, "denied")

	x, y := c.want(ask("flush", nil), "flushed"), c.want(ask("flush", nil), "flushed")
	if !x.Saved || x.Args.Handle == y.Args.Handle || x.Args.Definition.Output != y.Args.Definition.Output {
		t.Fatalf("%+v %+v", x, y)
	}
	bad := uuid()
	c.line("nope")
	c.line(`{"op":"search"}`)
	c.line(`{"id":"` + bad + `","op":"search","saved":true}`)
	if r := c.await(bad); r.status() != "denied" {
		t.Fatal(r)
	}
	c.want(ask("unmount", object{"name": "p"}), "unmounted")
	c.want(stroke(3), "denied")
	c.want(mount("p", "pencils"), "mounted", "revision", 2)
	c.want(stroke(3), "committed", "revision", 3)
	c.close()
	if strings.Count(c.stderr.String(), "ignoring a line") != 2 {
		t.Fatal(c.stderr.String())
	}
	if got := p.copy("p"); got.Revision != 3 || got.Program != "pencils" || got.Changes[2]["size"] != 3.0 {
		t.Fatal(got)
	}
}

func TestRetryIgnoresFormattingOnly(t *testing.T) {
	t.Parallel()
	c := newProject(t).start("")
	c.want(mount("c", "counter"), "mounted")
	id := uuid()
	c.line(`{"id":"` + id + `","op":"dispatch","args":{"target":"c","op":"add","args":{"by":2}}}`)
	a := c.await(id)
	c.line(`{"args":{"args":{"by":2.0},"op":"add","target":"c"},"op":"dispatch","id":"` + id + `"}`)
	if b := c.await(id); !reflect.DeepEqual(a, b) {
		t.Fatalf("%+v %+v", a, b)
	}
	c.close()
}

func TestInstancesAreIndependentAndSavedIsHonest(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	c := p.start("")
	c.want(mount("a", "counter"), "mounted")
	c.want(mount("b", "counter"), "mounted")
	c.want(mount("h", "human"), "mounted")
	count := func(view string) request { return dispatch("h", "eval", object{"text": "count()", "view": view}) }
	add := func(target string, by int) request { return dispatch(target, "add", object{"by": by}) }

	r := c.want(add("a", 5), "accepted", "revision", 1, "total", 5)
	c.want(add("b", 7), "accepted", "revision", 1, "total", 7)
	if r.Saved || c.want(count("a"), "ok", "result", 1).Saved {
		t.Fatal("nothing was flushed")
	}
	c.want(dispatch("a", "add", object{"by": 1.5}), "failed")
	c.want(dispatch("h", "eval", object{"text": "value($1)", "view": "missing"}), "denied")
	c.want(dispatch("h", "eval", object{"text": "value($2)", "view": "a"}), "failed")

	// One instance's flush covers the other's change.
	if !c.want(dispatch("b", "save", nil), "flushed", "total", 7).Saved {
		t.Fatal("save must be saved")
	}
	if !c.want(count("a"), "ok", "result", 1, "revision", 1).Saved {
		t.Fatal("the viewed change was flushed")
	}
	c.want(add("a", -2), "accepted", "revision", 2, "total", 3)
	c.close()
	c = p.start("")
	c.want(mount("a", "counter"), "mounted", "revision", 2)
	c.want(add("a", 1), "accepted", "revision", 3, "total", 4)
	c.want(add("b", 1), "denied")
	c.close()
	if p.copy("a").Revision != 3 || p.copy("b").Revision != 1 {
		t.Fatal("instances were mixed up")
	}
}

func TestThinkOverlapsAndKeepsItsView(t *testing.T) {
	t.Parallel()
	c := newProject(t).start("", "-think-delay", "700ms")
	c.want(mount("p", "pencils"), "mounted")
	c.want(mount("t", "think"), "mounted")
	c.want(mount("h", "human"), "mounted")
	one := c.want(stroke(1), "committed")
	question := dispatch("t", "ask", object{"text": "what is this?", "view": "p"})
	c.send(question)
	c.want(stroke(2), "committed", "revision", 2)
	c.want(dispatch("h", "eval", object{"text": "value($2)", "view": "p"}), "ok", "revision", 2)
	c.send(question) // still running, so it shares the answer
	if len(c.early) != 0 {
		t.Fatal("think did not overlap")
	}
	a, b := c.await(question.ID), c.await(question.ID)
	check(t, a, "ok", "revision", 1)
	if !reflect.DeepEqual(a, b) || !a.Saved || !strings.Contains(a.Args.Value["text"].(string), "what is this?") {
		t.Fatalf("%+v %+v", a, b)
	}
	// A change keeps its request's handle, which the stroke's reply cites.
	want := one.Args.Definition.Dependencies
	if !reflect.DeepEqual(a.Args.Definition.Dependencies, want) || fmt.Sprint(a.Args.Value["references"]) != fmt.Sprint(want) {
		t.Fatalf("%+v, want %v", a, want)
	}
	// Closing waits for work in flight.
	late := dispatch("t", "ask", object{"text": "still there?"})
	c.send(late)
	c.in.Close()
	check(t, c.await(late.ID), "ok", "revision", 0)
	c.close()
}

func TestInterruptedModelCallIsFinal(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	c := p.start("", "-think-delay", "1m")
	c.want(mount("t", "think"), "mounted")
	q := dispatch("t", "ask", object{"text": "hello"})
	c.send(q)
	for !bytes.Contains(p.read(), []byte(`"kind":"call"`)) {
		time.Sleep(5 * time.Millisecond)
	}
	c.cmd.Process.Kill()
	c.killed()
	for range 2 {
		c = p.start("")
		if r := c.want(q, "interrupted"); len(r.Args.Value) != 1 {
			t.Fatal(r)
		}
		c.close()
	}
}

// A program written by the test, reached without rebuilding anything.
func (p *project) install(name string, needs []string, step string) {
	p.t.Helper()
	if p.programs == "../../programs" {
		p.programs = p.t.TempDir()
	}
	dir := filepath.Join(p.programs, name)
	meta, _ := json.Marshal(object{"name": name, "version": 3, "operations": []string{"go"}, "needs": needs})
	core := "module.exports = { initial: () => ({}), step(state, event) {\nif (event.kind === 'restore') return { state: { revision: event.revision, changes: event.changes }, effects: [] }\n" + step + "\n} }\n"
	err := os.MkdirAll(dir, 0o755)
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "program.json"), meta, 0o644)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, "core.js"), []byte(core), 0o644)
	}
	if err != nil {
		p.t.Fatal(err)
	}
}

const relay = `
  if (event.kind === 'request') return { state, effects: [{ call: event.value, ref: 'r' }] }
  return { state, effects: [{ reply: { ref: event.ref, value: event.value } }] }`

func TestNewProgramAndItsLimits(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.install("relay", []string{"storage", "think", "other"}, relay)
	p.install("other", nil, relay)
	os.MkdirAll(filepath.Join(p.programs, "broken"), 0o755)
	os.WriteFile(filepath.Join(p.programs, "broken", "program.json"), []byte("{"), 0o644)
	c := p.start("")
	c.want(mount("r", "relay"), "mounted")
	c.want(mount("o", "other"), "mounted")
	call := func(from, target, op string, args any) any {
		t.Helper()
		value := object{"op": op, "args": args}
		if target != "" {
			value["target"] = target
		}
		r := c.do(dispatch(from, "go", value))
		inner, _ := r.Args.Value["value"].(object)
		if r.Args.Value["ref"] != "r" || inner == nil {
			t.Fatalf("%+v", r)
		}
		return inner["status"]
	}
	for _, x := range []struct {
		from, target, op string
		args             any
		want             string
	}{
		{"r", "storage", "persist", object{"base": 0, "change": "line\u2028<break>"}, "accepted"},
		{"r", "storage", "persist", object{"base": 0, "change": 1}, "failed"},
		{"r", "storage", "persist", object{"base": 1}, "failed"},
		{"r", "storage", "read", nil, "denied"},
		{"r", "", "flush", nil, "flushed"},
		{"r", "", "persist", nil, "denied"},
		{"r", "think", "ask", object{"text": "hi"}, "ok"},
		{"r", "think", "ask", object{"text": "hi", "view": "o"}, "denied"},
		{"r", "human", "eval", object{"text": "count()"}, "denied"},
		{"r", "other", "go", nil, "denied"},
		{"o", "storage", "persist", object{"base": 0, "change": 1}, "denied"},
		{"o", "", "flush", nil, "flushed"},
	} {
		if got := call(x.from, x.target, x.op, x.args); got != x.want {
			t.Fatalf("%+v gave %v", x, got)
		}
	}
	c.close()
	if !strings.Contains(c.stderr.String(), "skipping program broken") {
		t.Fatal(c.stderr.String())
	}
	raw, _ := os.ReadFile(filepath.Join(p.dir, "r.skai.json"))
	if !bytes.Contains(raw, []byte(`"revision":1,`)) {
		t.Fatalf("%s", raw)
	}
}

// Persists, then does what the request says.
const naughty = `
  const act = {
    ok: [{ reply: { status: 'done', seen: state.changes.length } }],
    twice: [{ reply: 1 }, { reply: 2 }],
    later: [{ reply: 1 }, { call: { op: 'flush' }, ref: 'again' }],
    never: [],
    junk: [{ nonsense: 1 }],
  }
  if (event.kind === 'request') {
    state = { ...state, todo: event.value }
    if (event.value === 'early') throw Error('early trouble')
    const persist = { call: { target: 'storage', op: 'persist', args: { base: state.revision, change: event.value } }, ref: 'p' }
    return { state, effects: event.value === 'double' ? [persist, persist] : [persist] }
  }
  if (event.ref === 'again') return { state, effects: [{ reply: 2 }] }
  if (state.todo === 'double') {
    if (event.value.status === 'accepted') return { state: { ...state, first: event.value }, effects: [] }
    return { state, effects: [{ reply: event.value }] }
  }
  if (state.todo === 'throw') throw Error('late trouble')
  if (state.todo === 'exit') process.exit(3)
  if (state.todo === 'print') console.log('{"effects":[]}')
  return { state: { ...state, revision: event.value.revision, changes: [...state.changes, 0] }, effects: act[state.todo] || act.ok }`

func TestBadCores(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	p.install("naughty", []string{"storage"}, naughty)
	p.install("unloadable", nil, "}}} syntax")
	c := p.start("")
	c.want(mount("n", "naughty"), "mounted")
	c.want(mount("m", "naughty"), "mounted")
	c.want(mount("u", "unloadable"), "mounted")
	c.want(dispatch("u", "go", nil), "failed")
	c.want(dispatch("n", "go", "early"), "failed", "error", "early trouble")
	for i, what := range []struct{ do, status string }{
		{"ok", "done"}, {"throw", "failed"}, {"twice", "failed"}, {"later", "failed"},
		{"never", "failed"}, {"junk", "failed"}, {"exit", "failed"}, {"print", "done"}, {"double", "failed"},
	} {
		q := dispatch("n", "go", what.do)
		r := c.want(q, what.status)
		if again := c.do(q); !reflect.DeepEqual(r.Args, again.Args) {
			t.Fatalf("%+v %+v", r, again)
		}
		// The change stayed, and the other instance never noticed.
		c.want(mount("n", "naughty"), "mounted", "revision", i+1)
		c.want(dispatch("m", "go", "ok"), "done", "seen", i)
	}
	c.close()
}

func exists(pid int) bool { return syscall.Kill(pid, 0) == nil }

func TestProgramsDieWithTheSupervisor(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	pids := filepath.Join(t.TempDir(), "pids")
	p.install("sleeper", nil, fmt.Sprintf(`
  require('fs').appendFileSync(%q, process.pid + '\n')
  if (event.value === 'spin') for (;;);
  return { state, effects: [{ reply: {} }] }`, pids))
	c := p.start("")
	c.want(mount("idle", "sleeper"), "mounted")
	c.want(mount("busy", "sleeper"), "mounted")
	c.do(dispatch("idle", "go", nil))
	c.send(dispatch("busy", "go", "spin"))
	var lines []string
	deadline := time.Now().Add(20 * time.Second)
	for len(lines) < 2 {
		if time.Now().After(deadline) {
			t.Fatal("programs did not start")
		}
		time.Sleep(10 * time.Millisecond)
		raw, _ := os.ReadFile(pids)
		lines = strings.Fields(string(raw))
	}
	c.cmd.Process.Kill()
	c.cmd.Process.Wait()
	for _, line := range lines {
		pid, _ := strconv.Atoi(line)
		for exists(pid) {
			if time.Now().After(deadline) {
				syscall.Kill(pid, syscall.SIGKILL)
				t.Fatalf("program %d outlived its supervisor", pid)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}

func TestProjectCopy(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	path := filepath.Join(p.dir, "c.skai.json")
	add := func() request { return dispatch("c", "add", object{"by": 1}) }
	session := func(copy string, revision int) {
		t.Helper()
		c := p.start("")
		c.want(mount("c", "counter"), "mounted", "copy", copy, "revision", revision)
		c.want(add(), "accepted", "revision", revision+1)
		c.close()
	}
	session("ok", 0)
	old, _ := os.ReadFile(path)
	session("ok", 1)
	os.WriteFile(path, old, 0o644) // behind
	c := p.start("")
	c.close()
	if p.copy("c").Revision != 2 {
		t.Fatal("not refreshed")
	}
	os.Remove(path)
	c = p.start("")
	c.close()
	if p.copy("c").Revision != 2 {
		t.Fatal("not restored")
	}
	foreign := []byte(`{"mine":true}`)
	os.WriteFile(path, foreign, 0o644)
	session("conflict", 2)
	if got, _ := os.ReadFile(path); !bytes.Equal(got, foreign) {
		t.Fatalf("overwrote %s", got)
	}
	os.Remove(path)
	session("ok", 3)
}

func TestSyncCost(t *testing.T) {
	t.Parallel()
	measure := func(strokes int) (syncs, steps int) {
		p := newProject(t)
		path := filepath.Join(t.TempDir(), "stats")
		c := p.start("", "-stats", path)
		c.want(mount("p", "pencils"), "mounted")
		for i := range strokes {
			if r := c.want(stroke(i+1), "committed", "revision", i+1); !r.Saved {
				t.Fatal("not saved")
			}
		}
		s := p.stats(c, path)
		if s.Flushed_bytes != len(p.read()) {
			t.Fatalf("%+v but the journal has %d bytes", s, len(p.read()))
		}
		return s.Syncs, s.Steps
	}
	few, _ := measure(1)
	many, _ := measure(11)
	t.Logf("%d syncs for 1 stroke, %d for 11", few, many)
	if few != 3 || many-few != 10 {
		t.Fatal("a saved stroke must cost one sync, a session two more")
	}
}

func TestWriteAndSyncFailures(t *testing.T) {
	t.Parallel()
	for _, op := range []string{"write", "sync"} {
		for n := 0; ; n++ {
			p := newProject(t)
			c := p.start(fmt.Sprintf("%s:%d", op, n))
			script := []request{mount("p", "pencils"), stroke(1), stroke(2)}
			var saved []*reply
			for _, q := range script {
				r := c.try(q)
				if r == nil {
					break
				}
				if r.Saved {
					saved = append(saved, r)
				}
			}
			c.in.Close()
			if r := c.next(); r != nil {
				t.Fatalf("%s %d: replied after stopping: %+v", op, n, r)
			}
			finished := c.cmd.Wait() == nil
			if finished {
				if n < 3 {
					t.Fatalf("only %d %ss", n, op)
				}
				break
			}
			if !strings.Contains(c.stderr.String(), "injected") {
				t.Fatal(c.stderr.String())
			}
			c = p.start("")
			c.want(mount("p", "pencils"), "mounted")
			for i, q := range script[1:] {
				c.want(q, c.do(q).status().(string), "revision", i+1)
			}
			for _, r := range saved {
				if got := c.do(script[int(r.Args.Value["revision"].(float64))]); !reflect.DeepEqual(got, r) {
					t.Fatalf("%s %d: saved %+v, now %+v", op, n, r, got)
				}
			}
			c.close()
			if p.copy("p").Revision != 2 {
				t.Fatal("wrong copy")
			}
		}
	}
}

func TestJournalDamage(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	c := p.start("")
	c.want(mount("p", "pencils"), "mounted")
	c.want(mount("c", "counter"), "mounted")
	c.want(stroke(1), "committed")
	c.want(dispatch("c", "add", object{"by": 1}), "accepted")
	c.want(dispatch("c", "add", object{"by": 2}), "accepted")
	c.cmd.Process.Kill()
	c.killed()
	good := p.read()
	marker := bytes.LastIndex(good, []byte(`"kind":"flush"`))
	end := marker + bytes.IndexByte(good[marker:], '\n') + 1
	if marker < 0 || end >= len(good) {
		t.Fatal("no unflushed tail")
	}
	opens := func(damaged []byte) {
		t.Helper()
		os.WriteFile(p.journal, damaged, 0o600)
		c := p.start("")
		c.want(mount("p", "pencils"), "mounted", "revision", 1)
		c.want(stroke(2), "committed", "revision", 2)
		c.close()
		c = p.start("") // what was kept is sound
		c.want(mount("p", "pencils"), "mounted", "revision", 2)
		c.close()
		os.RemoveAll(p.dir)
	}
	refuses := func(damaged []byte, why string) {
		t.Helper()
		os.WriteFile(p.journal, damaged, 0o600)
		p.start("").refuses(why)
		if !bytes.Equal(p.read(), damaged) {
			t.Fatal("the journal was touched")
		}
	}
	flip := func(at int) []byte {
		b := bytes.Clone(good)
		b[at] ^= 1
		return b
	}
	for _, at := range []int{end, end + 70, (end + len(good)) / 2, len(good) - 1} {
		opens(flip(at))
		opens(good[:at])
	}
	opens(append(bytes.Clone(good), "garbage\n\x00\x00"...))

	firstLine := bytes.IndexByte(good, '\n') + 1
	secondLine := firstLine + bytes.IndexByte(good[firstLine:], '\n')
	for _, at := range []int{firstLine, firstLine + 90, secondLine, marker - 100, marker} {
		refuses(flip(at), "corrupt")
	}
	refuses(append(bytes.Clone(good[:firstLine]), good[secondLine+1:]...), "corrupt")
	// The newline before the last flush, with nothing after that flush.
	joined := bytes.LastIndexByte(good[:marker], '\n')
	refuses(flip(joined)[:end], "corrupt")
	refuses(flip(3), "header is damaged")
	refuses([]byte("someone's notes\n"), "not a V4 journal")
}

func TestOneWriterOutsideTheProject(t *testing.T) {
	t.Parallel()
	p := newProject(t)
	c := p.start("")
	c.do(ask("search", nil))
	p.start("").refuses("in use")
	c.close()
	p.journal = filepath.Join(p.dir, "journal")
	p.start("").refuses("outside the project")
}

var callRecord = regexp.MustCompile(`"kind":"call","id":"([^"]+)"`)

// TestKillAtEveryStep kills a session at each step, reopens, adds another
// stroke first so that revisions could be confused, then retries everything.
func TestKillAtEveryStep(t *testing.T) {
	script := func() []request {
		return []request{
			mount("p", "pencils"), mount("c", "counter"), mount("t", "think"),
			dispatch("c", "add", object{"by": 3}), // unflushed until the stroke
			stroke(1),
			dispatch("t", "ask", object{"text": "why?", "view": "p"}),
			dispatch("c", "add", object{"by": 4}), // unflushed until close
		}
	}
	for _, mode := range []struct {
		name    string
		flags   []string
		prepare int // first kill a session here, so that recovery is what gets killed
	}{
		{"kill", nil, 0},
		{"power", []string{"-lose-unflushed"}, 0},
		{"recovery-power", []string{"-lose-unflushed"}, 57},
	} {
		t.Run(mode.name, func(t *testing.T) {
			t.Parallel()
			const lanes = 6
			for lane := range lanes {
				t.Run("", func(t *testing.T) {
					t.Parallel()
					for n := lane + 1; ; n += lanes {
						if n > 2000 {
							t.Fatal("the run never finishes")
						}
						p, q := newProject(t), script()
						promised := map[string]*reply{}
						play := func(flags ...string) bool {
							c := p.start("", flags...)
							for _, x := range q {
								r := c.try(x)
								if r == nil {
									break
								}
								if old := promised[r.ID]; old != nil && !keeps(old, r) {
									t.Fatalf("step %d: promised %+v, then %+v", n, old, r)
								}
								if r.Saved {
									promised[r.ID] = r
								}
							}
							return c.killed()
						}
						if mode.prepare > 0 && !play("-crash-at", strconv.Itoa(mode.prepare)) {
							t.Fatal("not killed while preparing")
						}
						if !play(append(mode.flags, "-crash-at", strconv.Itoa(n))...) {
							return
						}
						recovered(t, p, q, promised, n)
					}
				})
			}
		})
	}
}

// keeps reports whether now honours an earlier saved reply. The record of a
// reply follows the flush it reports, so power loss can take the record and
// leave the change. The supervisor then vouches for the revision in its own
// words, which is all the retry table promises.
func keeps(old, now *reply) bool {
	if now.Args.Definition.Producer == "supervisor/recover@1" {
		return now.Saved && old.Args.Value["revision"] == now.Args.Value["revision"]
	}
	return reflect.DeepEqual(old, now)
}

func recovered(t *testing.T, p project, q []request, promised map[string]*reply, n int) {
	t.Helper()
	c := p.start("")
	c.want(q[0], "mounted")
	extra := c.want(stroke(9), "committed").Args.Value["revision"].(float64)
	answers := map[string]*reply{}
	for _, x := range q {
		r := c.do(x)
		if old := promised[x.ID]; old != nil && !keeps(old, r) {
			t.Fatalf("step %d: promised %+v, now %+v", n, old, r)
		}
		answers[x.ID] = r
	}
	for _, i := range []int{3, 6} {
		if s := answers[q[i].ID].status(); s != "accepted" {
			t.Fatalf("step %d: add gave %v", n, s)
		}
	}
	if s := answers[q[5].ID].status(); s != "ok" && s != "interrupted" {
		t.Fatalf("step %d: ask gave %v", n, s)
	}
	if s := answers[q[4].ID].status(); s != "accepted" && s != "committed" {
		t.Fatalf("step %d: stroke gave %v", n, s)
	}
	c.close()

	// Each change is there once, at the revision its answer names.
	marks, adds := p.copy("p"), p.copy("c")
	at := func(c copied, r any) object { return c.Changes[int(r.(float64))-1] }
	if marks.Revision != 2 || at(marks, extra)["size"] != 9.0 || at(marks, answers[q[4].ID].Args.Value["revision"])["size"] != 1.0 {
		t.Fatalf("step %d: %+v", n, marks)
	}
	if adds.Revision != 2 || at(adds, answers[q[3].ID].Args.Value["revision"])["by"] != 3.0 || at(adds, answers[q[6].ID].Args.Value["revision"])["by"] != 4.0 {
		t.Fatalf("step %d: %+v", n, adds)
	}
	if calls := callRecord.FindAllSubmatch(p.read(), -1); len(calls) != 1 {
		t.Fatalf("step %d: %d model calls", n, len(calls))
	}
	if n%4 != 0 {
		return // the rest is slow and does not vary much by step
	}
	// And the answers are final.
	c = p.start("")
	for _, x := range q {
		if r := c.do(x); !reflect.DeepEqual(r.Args, answers[x.ID].Args) {
			t.Fatalf("step %d: %+v became %+v", n, answers[x.ID], r)
		}
	}
	c.close()
}

// A core that asks a model and then records the answer. The model must be
// asked once whatever happens, and its answer must not be lost.
func TestKillDuringNestedModelCall(t *testing.T) {
	t.Parallel()
	const lanes = 6
	for lane := range lanes {
		t.Run("", func(t *testing.T) {
			t.Parallel()
			for n := lane + 1; n < 2000; n += lanes {
				p := newProject(t)
				p.install("notes", []string{"storage", "think"}, `
  const say = effect => ({ state, effects: [effect] })
  if (event.kind === 'request') return say({ call: { target: 'think', op: 'ask', args: { text: 'title?' } }, ref: 't' })
  if (event.value.status === 'interrupted') return say({ reply: event.value })
  if (event.ref === 't') return say({ call: { target: 'storage', op: 'persist', args: { base: state.revision, change: event.value } }, ref: 's' })
  return say({ reply: event.value })`)
				m, q := mount("n", "notes"), dispatch("n", "go", nil)
				c := p.start("", "-crash-at", strconv.Itoa(n))
				if c.try(m) != nil {
					c.try(q)
				}
				if !c.killed() {
					return
				}
				c = p.start("")
				c.do(m)
				r := c.do(q)
				c.close()
				switch r.status() {
				case "accepted":
					if p.copy("n").Revision != 1 {
						t.Fatal("wrong revision")
					}
				case "interrupted":
				default:
					t.Fatalf("step %d: %+v", n, r)
				}
				if calls := callRecord.FindAll(p.read(), -1); len(calls) != 1 {
					t.Fatalf("step %d: %d model calls", n, len(calls))
				}
			}
			t.Fatal("the run never finishes")
		})
	}
}
