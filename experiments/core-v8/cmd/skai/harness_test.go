package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The test binary doubles as the executable, so every test here drives a real
// supervisor process through its public interface.
func TestMain(m *testing.M) {
	if os.Getenv("SKAI_TEST_CHILD") == "" {
		os.Exit(m.Run())
	}
	if op, n, ok := strings.Cut(os.Getenv("SKAI_TEST_FAIL"), ":"); ok {
		left, _ := strconv.Atoi(n)
		wrapJournal = func(f File) File { return &failing{f, op, left} }
	}
	main()
}

// failing passes left operations of one kind through, then fails them.
type failing struct {
	File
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
	if f.op == "nosync" { // to make long histories quickly
		return nil
	}
	if f.spent("sync") {
		return errors.New("injected sync failure")
	}
	return f.File.Sync()
}

type pt = [2]float64

type reply struct {
	ID, Op string
	Saved  bool
	Value  Object
}

func (r *reply) handle() string { h, _ := r.Value["handle"].(string); return h }

func ask(op string, args Object) Object {
	var b [16]byte
	rand.Read(b[:])
	return Object{"id": fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:]), "op": op, "args": args}
}
func by(who string, q Object) Object { q["by"] = who; return q }

// h is a handle to be recorded. A part is a name, or another of these.
func h(value any, parts ...any) Object {
	return Object{"value": value, "parts": append([]any{}, parts...)}
}

// nameOf is what a handle with this content is called, worked out here.
func nameOf(value any, parts ...any) string {
	return fmt.Sprintf("h/%x", sha256.Sum256(encode(h(value, parts...))))
}

// center is what things are placed from when nothing else is named.
var center = nameOf("canvas")

func mark(path ...pt) Object { return h(Object{"path": path}) }

// draw places a path as it lies on the canvas, sent from its own start.
func draw(path ...pt) Object {
	own := []pt{}
	for _, p := range path {
		own = append(own, pt{p[0] - path[0][0], p[1] - path[0][1]})
	}
	return place(mark(own...), path[0][0], path[0][1])
}
func place(thing any, dx, dy float64, from ...any) Object {
	return h(Object{"op": "place", "dx": dx, "dy": dy}, append([]any{thing}, from...)...)
}
func write(text string, dx, dy float64, from ...any) Object {
	return h(Object{"op": "place", "dx": dx, "dy": dy, "core": "word", "args": Object{"text": text}}, from...)
}
func combine(core string, args Object, lasts ...any) Object {
	return h(Object{"op": "combine", "core": core, "args": args}, lasts...)
}
func move(last string, dx, dy float64, from ...any) Object {
	return h(Object{"op": "move", "dx": dx, "dy": dy}, append([]any{last}, from...)...)
}
func copyOf(last string, dx, dy float64, from ...any) Object {
	return h(Object{"op": "copy", "dx": dx, "dy": dy}, append([]any{last}, from...)...)
}
func remove(last string) Object  { return h(Object{"op": "remove"}, last) }
func undo(version string) Object { return h(Object{"op": "undo"}, version) }

type journal struct {
	t          testing.TB
	path, apps string
}

func newJournal(t testing.TB) journal {
	return journal{t, filepath.Join(t.TempDir(), "journal"), "../../apps"}
}

func (j journal) read() []byte {
	j.t.Helper()
	b, err := os.ReadFile(j.path)
	if err != nil {
		j.t.Fatal(err)
	}
	return b
}

func (j journal) clone(t testing.TB) journal {
	k := newJournal(t)
	k.apps = j.apps
	if err := os.WriteFile(k.path, j.read(), 0o600); err != nil {
		t.Fatal(err)
	}
	return k
}

// app adds a file to a copy of the applications.
func (j *journal) app(files map[string]string) {
	j.t.Helper()
	dir := j.t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(j.apps)); err != nil {
		j.t.Fatal(err)
	}
	j.apps = dir
	for name, text := range files {
		path := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			j.t.Fatal(err)
		}
	}
}

type child struct {
	t      testing.TB
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
	stderr bytes.Buffer
}

func (j journal) start(fail string, flags ...string) *child {
	j.t.Helper()
	return j.startProgram(os.Args[0], fail, flags...)
}

func (j journal) startProgram(program, fail string, flags ...string) *child {
	j.t.Helper()
	c := &child{t: j.t, cmd: exec.Command(program, append([]string{"-journal", j.path, "-apps", j.apps}, flags...)...)}
	c.cmd.Env = append(os.Environ(), "SKAI_TEST_CHILD=1", "SKAI_TEST_FAIL="+fail)
	c.cmd.Stderr = &c.stderr
	c.cmd.WaitDelay = 5 * time.Second // a leaked application would hold stderr open
	c.in, _ = c.cmd.StdinPipe()
	out, _ := c.cmd.StdoutPipe()
	c.out = bufio.NewReader(out)
	if err := c.cmd.Start(); err != nil {
		j.t.Fatal(err)
	}
	j.t.Cleanup(func() { c.cmd.Process.Kill() })
	return c
}

// open starts a supervisor with the canvas mounted as c.
func (j journal) open(flags ...string) *child {
	j.t.Helper()
	c := j.start("", flags...)
	c.mount("c", "canvas")
	return c
}

func (c *child) mount(name, app string) {
	c.t.Helper()
	if r := c.do(ask("mount", Object{"name": name, "app": app})); r.Value["status"] != "mounted" {
		c.t.Fatalf("mount: %v", r.Value)
	}
}

// try returns nil once the supervisor is gone.
func (c *child) try(q Object) *reply {
	c.t.Helper()
	c.in.Write(append(encode(q), '\n'))
	b, err := c.out.ReadBytes('\n')
	if err != nil {
		return nil
	}
	r := new(reply)
	if err := json.Unmarshal(b, r); err != nil || r.ID != q["id"] || r.Op != q["op"] {
		c.t.Fatalf("bad reply %q to %v: %v", b, q, err)
	}
	return r
}

func (c *child) do(q Object) *reply {
	c.t.Helper()
	r := c.try(q)
	if r == nil {
		c.cmd.Wait()
		c.t.Fatalf("no reply to %v: %s", q, c.stderr.String())
	}
	return r
}

// given asks for a frame.
func (c *child) given(who string, of ...string) string {
	c.t.Helper()
	r := c.do(frameFor(who, of...))
	if r.handle() == "" {
		c.t.Fatalf("no frame: %v", r.Value)
	}
	return r.handle()
}
func frameFor(who string, of ...string) Object {
	args := Object{"target": "c"}
	if of != nil {
		args["of"] = of
	}
	return by(who, ask("frame", args))
}
func act(who, frame string, output any) Object {
	return by(who, ask("act", Object{"target": "c", "frame": frame, "output": output}))
}

func (c *child) lands(q Object) string {
	c.t.Helper()
	r := c.do(q)
	if r.Value["status"] != "landed" || !r.Saved {
		c.t.Fatalf("%v: %+v", q, r)
	}
	return r.handle()
}

// does acts from a new frame.
func (c *child) does(who string, output any) string {
	c.t.Helper()
	return c.lands(act(who, c.given(who), output))
}

// loses checks why, and what it is told is there now.
func (c *child) loses(q Object, why string, now ...string) string {
	c.t.Helper()
	r := c.do(q)
	text, _ := r.Value["why"].(string)
	if r.Value["status"] != "lost" || !r.Saved || !strings.Contains(text, why) {
		c.t.Fatalf("%v: want it lost for %q, got %+v", q, why, r)
	}
	lost := c.get(r.handle())
	same(c.t, "the lost handle", lost.Value, any(map[string]any{"lost": text}))
	same(c.t, "what is there now", append([]string{}, lost.Parts[1:]...), append([]string{}, now...))
	return r.handle()
}

func (c *child) refused(q Object, reason string) {
	c.t.Helper()
	r := c.do(q)
	text, _ := r.Value["error"].(string)
	if r.Value["status"] != "failed" || r.Saved || !strings.Contains(text, reason) {
		c.t.Fatalf("%v: want a refusal about %q, got %+v", q, reason, r)
	}
}

type made struct {
	Handle string
	Value  any
	Parts  []string
}

func (m made) field(name string) any { return m.Value.(map[string]any)[name] }

// get reads a handle and checks that it is the hash of its content.
func (c *child) get(handle string) (m made) {
	c.t.Helper()
	r := c.do(ask("read", Object{"target": "c", "handle": handle}))
	content := encode(Object{"parts": r.Value["parts"], "value": r.Value["value"]})
	if want := fmt.Sprintf("h/%x", sha256.Sum256(content)); want != handle {
		c.t.Fatalf("%s is really %s: %s", handle, want, content)
	}
	json.Unmarshal(encode(r.Value), &m)
	return m
}

type item struct {
	Item, Last, Thing string
	From              string
	Dx, Dy            float64
	Gone              bool
}

func (c *child) state(version ...string) (string, []item) {
	c.t.Helper()
	args := Object{"target": "c"}
	if version != nil {
		args["handle"] = version[0]
	}
	r := c.do(ask("state", args))
	var s struct{ Items []item }
	if json.Unmarshal(encode(r.Value["state"]), &s) != nil || s.Items == nil {
		c.t.Fatal(r.Value)
	}
	return r.handle(), s.Items
}

// items are those still there.
func (c *child) items() []item {
	c.t.Helper()
	_, items := c.state()
	return present(items)
}
func present(items []item) []item {
	here := []item{}
	for _, i := range items {
		if !i.Gone {
			here = append(here, i)
		}
	}
	return here
}

// where is each item, measured from the center.
func where(items []item) map[string]pt {
	at := map[string]pt{center: {}}
	for len(at) <= len(items) {
		for _, i := range items {
			if p, ok := at[i.From]; ok {
				at[i.Item] = pt{p[0] + i.Dx, p[1] + i.Dy}
			}
		}
	}
	return at
}

// ink is every mark on the canvas, as points measured from the center.
func (c *child) ink() [][]pt {
	c.t.Helper()
	_, items := c.state()
	var out [][]pt
	var walk func(handle string, x, y float64)
	walk = func(handle string, x, y float64) {
		var v struct {
			Path []pt
			At   []struct{ Dx, Dy float64 }
		}
		m := c.get(handle)
		json.Unmarshal(encode(m.Value), &v)
		if v.Path != nil {
			line := []pt{}
			for _, p := range v.Path {
				line = append(line, pt{x + p[0], y + p[1]})
			}
			out = append(out, line)
		}
		for i, a := range v.At {
			walk(m.Parts[i], x+a.Dx, y+a.Dy)
		}
	}
	at := where(items)
	for _, i := range present(items) {
		walk(i.Thing, at[i.Item][0], at[i.Item][1])
	}
	return out
}

func (c *child) close() {
	c.t.Helper()
	c.in.Close()
	if b, _ := c.out.ReadBytes('\n'); len(b) > 0 {
		c.t.Fatalf("unexpected reply %s", b)
	}
	if err := c.cmd.Wait(); err != nil {
		c.t.Fatalf("close: %v: %s", err, c.stderr.String())
	}
}

func (c *child) killed() bool {
	c.in.Close()
	io.Copy(io.Discard, c.out)
	var exit *exec.ExitError
	err := c.cmd.Wait()
	return errors.As(err, &exit) && exit.Sys().(syscall.WaitStatus).Signal() == syscall.SIGKILL
}

func (c *child) refuses(reason string) {
	c.t.Helper()
	c.in.Close()
	if b, _ := c.out.ReadBytes('\n'); len(b) > 0 {
		c.t.Fatalf("replied %s", b)
	}
	if err := c.cmd.Wait(); err == nil || !strings.Contains(c.stderr.String(), reason) {
		c.t.Fatalf("want failure about %q, got %v: %s", reason, err, c.stderr.String())
	}
}

func same(t testing.TB, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: got %s, want %s", what, encode(got), encode(want))
	}
}
