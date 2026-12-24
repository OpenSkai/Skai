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
func dispatch(op string, args Object) Object {
	return ask("dispatch", Object{"target": "c", "op": op, "args": args})
}
func by(who string, q Object) Object { q["by"] = who; return q }

// draw takes a path as it lies on the canvas, and sends it from its own start.
func draw(path ...[2]float64) Object {
	x, y := path[0][0], path[0][1]
	own := [][2]float64{}
	for _, p := range path {
		own = append(own, [2]float64{p[0] - x, p[1] - y})
	}
	return put("mark", Object{"path": own}, at(nil, x, y, 1))
}
func put(core string, args Object, place any, items ...string) Object {
	a := Object{"core": core, "args": args}
	if place != nil {
		a["place"] = place
	}
	if items != nil {
		a["items"] = items
	}
	return dispatch("place", a)
}
func at(from any, dx, dy, scale float64) Object {
	return Object{"from": from, "dx": dx, "dy": dy, "scale": scale}
}
func move(item string, place Object) Object {
	return dispatch("move", Object{"item": item, "place": place})
}
func remove(item string) Object { return dispatch("remove", Object{"item": item}) }
func undo() Object              { return ask("undo", Object{"target": "c"}) }
func hold(handles ...string) Object {
	return ask("hold", Object{"target": "c", "handles": append([]string{}, handles...)})
}

func holding(handles ...any) any { return map[string]any{"holds": append([]any{}, handles...)} }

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

func (c *child) ok(q Object) *reply {
	c.t.Helper()
	r := c.do(q)
	if r.Value["status"] != "ok" || !r.Saved {
		c.t.Fatalf("%v: %+v", q, r)
	}
	return r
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
	Handle     string
	Definition struct {
		Producer     string
		Dependencies []string
		Previous     *string
	}
	Value Object
}

// follows is the revision before this one, "" for the first and "none" for a
// handle that is not a revision.
func (c *child) follows(handle string) string {
	c.t.Helper()
	definition := c.do(ask("read", Object{"target": "c", "handle": handle})).Value["definition"].(map[string]any)
	previous, ok := definition["previous"]
	if !ok {
		return "none"
	}
	h, _ := previous.(string)
	return h
}

// get reads a handle and checks that it is the hash of its content.
func (c *child) get(handle string) (m made) {
	c.t.Helper()
	r := c.do(ask("read", Object{"target": "c", "handle": handle}))
	content := encode(Object{"definition": r.Value["definition"], "value": r.Value["value"]})
	if want := fmt.Sprintf("h/%x", sha256.Sum256(content)); want != handle {
		c.t.Fatalf("%s is really %s: %s", handle, want, content)
	}
	json.Unmarshal(encode(r.Value), &m)
	return m
}

func (c *child) state(name string) (handle any, state any) {
	c.t.Helper()
	args := Object{"target": "c"}
	if name != "" {
		args["name"] = name
	}
	r := c.do(ask("state", args))
	if r.Value["status"] == "failed" {
		c.t.Fatal(r.Value)
	}
	return r.Value["handle"], r.Value["state"]
}

type item struct {
	Item, Thing   string
	From          *string
	Dx, Dy, Scale float64
}

func (c *child) items() (s struct{ Items []item }) {
	c.t.Helper()
	_, state := c.state("")
	json.Unmarshal(encode(state), &s)
	return s
}

// ink is every mark on the canvas, as points measured from the center.
func (c *child) ink() [][][2]float64 {
	c.t.Helper()
	items := c.items().Items
	where := map[string][2]float64{}
	var find func(string) [2]float64
	find = func(name string) [2]float64 {
		for _, i := range items {
			if i.Item == name {
				p := [2]float64{}
				if i.From != nil {
					p = find(*i.From)
				}
				return [2]float64{p[0] + i.Dx, p[1] + i.Dy}
			}
		}
		c.t.Fatalf("placed from %s, which is gone", name)
		return [2]float64{}
	}
	var out [][][2]float64
	var walk func(handle string, x, y, scale float64)
	walk = func(handle string, x, y, scale float64) {
		var v struct {
			Path [][2]float64
			At   []struct{ Dx, Dy, Scale float64 }
		}
		m := c.get(handle)
		json.Unmarshal(encode(m.Value), &v)
		if v.Path != nil {
			line := [][2]float64{}
			for _, p := range v.Path {
				line = append(line, [2]float64{x + scale*p[0], y + scale*p[1]})
			}
			out = append(out, line)
		}
		for i, a := range v.At {
			walk(m.Definition.Dependencies[i], x+scale*a.Dx, y+scale*a.Dy, scale*a.Scale)
		}
	}
	for _, i := range items {
		where[i.Item] = find(i.Item)
		walk(i.Thing, where[i.Item][0], where[i.Item][1], i.Scale)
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
