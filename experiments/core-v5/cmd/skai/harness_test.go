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
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	skai "skai/v5"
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
	if path := os.Getenv("SKAI_TEST_CALLS"); path != "" {
		real := native
		native = func(delay time.Duration) []skai.Program {
			programs := real(delay)
			for i, p := range programs {
				programs[i].Run = func(op string, args json.RawMessage, view []skai.View) any {
					if p.LeavesSkai {
						f, _ := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
						fmt.Fprintf(f, "%s\n", args)
						f.Close()
					}
					return p.Run(op, args, view)
				}
			}
			return programs
		}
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

// reply is any message from the supervisor. A changed event has no ID.
type reply struct {
	ID        string
	Name      string
	Revisions map[string]int
	Op        string
	Saved     bool
	Args      struct {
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
func view(target, op string, args any, names ...string) request {
	return ask("dispatch", object{"target": target, "op": op, "args": args, "view": names})
}
func count(names ...string) request {
	return view("h", "eval", object{"text": "count()"}, names...)
}
func mark(size int) object {
	return object{"color": "#2159b3", "size": size, "points": [][]float64{{1, 2}, {1.1, 2}}}
}
func stroke(size int) request { return dispatch("p", "stroke", mark(size)) }

// note builds the args of an operation on conversation c.
func note(id string, more object) object {
	v := object{"conversation": "c", "id": id}
	for k, x := range more {
		v[k] = x
	}
	return v
}
func sized(text string) object { return object{"text": text, "width": 100, "height": 40} }

func (c *child) canvas() {
	c.t.Helper()
	c.want(mount("h", "human"), "mounted")
	c.want(mount("think", "think"), "mounted")
	c.want(ask("mount", object{"name": "p", "program": "pencils", "with": object{"think": "think"}}), "mounted")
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
	c.cmd.Env = append(os.Environ(), "SKAI_TEST_CHILD=1", "SKAI_TEST_FAIL="+env, "SKAI_TEST_CALLS="+p.journal+".calls")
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
	if r.Op == "changed" {
		if r.ID != "" || r.Name == "" || len(r.Revisions) == 0 {
			c.t.Fatalf("bad event %s", b)
		}
		return r
	}
	if r.Args.Handle == "" || r.Args.Definition.Output == "" || r.Args.Definition.Producer == "" || r.Args.Definition.Dependencies == nil {
		c.t.Fatalf("incomplete reply %s", b)
	}
	return r
}

// take returns the first message that fits, keeping the others for later.
func (c *child) take(fits func(*reply) bool) *reply {
	c.t.Helper()
	for i, r := range c.early {
		if fits(r) {
			c.early = append(c.early[:i:i], c.early[i+1:]...)
			return r
		}
	}
	for {
		r := c.next()
		if r == nil || fits(r) {
			return r
		}
		c.early = append(c.early, r)
	}
}

func (c *child) await(id string) *reply {
	c.t.Helper()
	return c.take(func(r *reply) bool { return r.ID == id })
}

// changed waits for an event about one instance reaching a revision.
func (c *child) changed(instance string, revision int) *reply {
	c.t.Helper()
	r := c.take(func(r *reply) bool { got, ok := r.Revisions[instance]; return ok && got == revision })
	if r == nil {
		c.t.Fatalf("no event for %s at %d", instance, revision)
	}
	return r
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
	for r := c.next(); r != nil; r = c.next() {
		if r.Op != "changed" {
			c.t.Fatalf("unexpected reply %+v", r)
		}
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
	Children          []copied
}

func (c copied) child(name string) copied {
	for _, k := range c.Children {
		if k.Instance == name {
			return k
		}
	}
	return copied{}
}

// notes folds a conversation's changes, as its core does.
func (c copied) notes() map[string]object {
	all := map[string]object{}
	for _, change := range c.Changes {
		for id, fields := range change["notes"].(object) {
			if all[id] == nil {
				all[id] = object{}
			}
			for k, v := range fields.(object) {
				all[id][k] = v
			}
		}
	}
	return all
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

func (p project) clone() project {
	p.t.Helper()
	q := newProject(p.t)
	q.programs = p.programs
	for from, to := range map[string]string{p.dir: q.dir, filepath.Dir(p.journal): filepath.Dir(q.journal)} {
		if err := os.CopyFS(to, os.DirFS(from)); err != nil {
			p.t.Fatal(err)
		}
	}
	return q
}

func (p project) calls() int {
	raw, _ := os.ReadFile(p.journal + ".calls")
	return bytes.Count(raw, []byte("\n"))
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
