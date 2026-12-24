package main

import (
	"bufio"
	"bytes"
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
)

// The test binary doubles as the executable, so these tests drive real supervisor
// processes through stdin and stdout.
func TestMain(m *testing.M) {
	if os.Getenv("SKAI3_TEST_CHILD") == "" {
		os.Exit(m.Run())
	}
	if op, n, ok := strings.Cut(os.Getenv("SKAI3_TEST_FAIL"), ":"); ok {
		left, _ := strconv.Atoi(n)
		wrapDisk = func(d disk) disk { return &failing{d, op, left} }
	}
	main()
}

// failing passes left operations of one kind through, then fails them.
type failing struct {
	disk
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
		n, _ := f.disk.Write(b[:len(b)/2]) // a full disk leaves half a line
		return n, errors.New("injected write failure")
	}
	return f.disk.Write(b)
}

func (f *failing) Sync() error {
	if f.op == "nosync" { // to make long histories quickly
		return nil
	}
	if f.spent("sync") {
		return errors.New("injected sync failure")
	}
	return f.disk.Sync()
}

// world is one log, and at most one supervisor of it.
type world struct {
	t      testing.TB
	path   string
	flags  []string
	fail   string
	cmd    *exec.Cmd
	in     io.WriteCloser
	out    *bufio.Reader
	stderr *bytes.Buffer
	ids    int
	early  map[string]map[string]any // answers that came before they were waited for
}

// newWorld leaves its log under name, if there is somewhere to leave it.
func newWorld(t testing.TB, name string, flags ...string) *world {
	t.Helper()
	w := &world{t: t, path: filepath.Join(t.TempDir(), "log"), flags: flags, early: map[string]map[string]any{}}
	t.Cleanup(func() {
		if w.cmd != nil {
			w.cmd.Process.Kill()
			w.cmd.Wait()
		}
		w.keep(name)
	})
	return w
}

func (w *world) keep(name string) {
	dir := os.Getenv("SKAI3_LOGS")
	if dir == "" || name == "" {
		return
	}
	data, err := os.ReadFile(w.path)
	if err == nil {
		err = os.MkdirAll(dir, 0o755)
	}
	if err == nil {
		err = os.WriteFile(filepath.Join(dir, name+".log"), data, 0o644)
	}
	if err != nil {
		w.t.Error(err)
	}
}

func start(t testing.TB, name string, flags ...string) *world {
	t.Helper()
	w := newWorld(t, name, flags...)
	w.start()
	return w
}

func (w *world) start(more ...string) {
	w.t.Helper()
	w.cmd = exec.Command(os.Args[0], append(append([]string{"-log", w.path}, w.flags...), more...)...)
	w.cmd.Env = append(os.Environ(), "SKAI3_TEST_CHILD=1", "SKAI3_TEST_FAIL="+w.fail)
	w.stderr = &bytes.Buffer{}
	w.cmd.Stderr = w.stderr
	w.in, _ = w.cmd.StdinPipe()
	out, _ := w.cmd.StdoutPipe()
	w.out = bufio.NewReader(out)
	w.early = map[string]map[string]any{}
	w.must(w.cmd.Start())
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) stop() {
	w.t.Helper()
	w.in.Close()
	rest, _ := io.ReadAll(w.out)
	err := w.cmd.Wait()
	w.cmd = nil
	if err != nil || len(rest) > 0 {
		w.t.Fatalf("close: %v, %q left, %s", err, rest, w.stderr)
	}
}

func (w *world) restart() { w.t.Helper(); w.stop(); w.start() }

// ends waits for a supervisor that is to end by itself, and gives its exit code, -1 if killed.
func (w *world) ends() int {
	w.in.Close()
	io.Copy(io.Discard, w.out)
	w.cmd.Wait()
	state := w.cmd.ProcessState
	w.cmd = nil
	if state.Sys().(syscall.WaitStatus).Signaled() {
		return -1
	}
	return state.ExitCode()
}

func (w *world) refusesToOpen(why string) {
	w.t.Helper()
	w.start()
	if code := w.ends(); code != 1 || !strings.Contains(w.stderr.String(), why) {
		w.t.Fatalf("want exit 1 about %q, got %d: %s", why, code, w.stderr)
	}
}

func (w *world) newID() string { w.ids++; return fmt.Sprintf("r%d", w.ids) }

func (w *world) raw(line string) { io.WriteString(w.in, line+"\n") }

func (w *world) ask(q object) string {
	if q["id"] == nil {
		q["id"] = w.newID()
	}
	line, err := json.Marshal(q)
	w.must(err)
	w.raw(string(line))
	return q["id"].(string)
}

// next reads any answer, or nil once the supervisor is gone.
func (w *world) next() object {
	w.t.Helper()
	line, err := w.out.ReadBytes('\n')
	if err != nil {
		return nil
	}
	var a object
	if err := json.Unmarshal(line, &a); err != nil {
		w.t.Fatalf("bad answer %q", line)
	}
	return a
}

// wait gives the answer to one id, whatever comes before it.
func (w *world) wait(id string) object {
	w.t.Helper()
	for w.early[id] == nil {
		a := w.next()
		if a == nil {
			return nil
		}
		w.early[a["id"].(string)] = a
	}
	a := w.early[id]
	delete(w.early, id)
	return a
}

func (w *world) do(q object) object {
	w.t.Helper()
	a := w.wait(w.ask(q))
	if a == nil {
		w.t.Fatalf("no answer to %v: %s", q, w.stderr)
	}
	return a
}

func (w *world) fails(q object, why string) {
	w.t.Helper()
	before := w.stats()
	a := w.do(q)
	text, _ := a["error"].(string)
	if text == "" || !strings.Contains(text, why) || len(a) != 2 {
		w.t.Fatalf("%v: want an error about %q, got %v", q, why, a)
	}
	same(w.t, "the log after an error", w.stats(), before)
}

func (w *world) stats() object {
	w.t.Helper()
	a := w.do(object{"op": "stats"})
	delete(a, "id")
	return a
}

type content struct {
	Value any
	Parts []string
}

type view struct {
	State   string
	Places  [][2]string
	Mine    []int
	Handles map[string]content
}

func (v view) at(place string) string {
	for _, p := range v.Places {
		if p[0] == place {
			return p[1]
		}
	}
	return ""
}

func (v view) names() []string {
	out := []string{}
	for _, p := range v.Places {
		out = append(out, p[0])
	}
	return out
}

func into[T any](t testing.TB, a object) (v T) {
	t.Helper()
	if a["error"] != nil {
		t.Fatalf("an error: %v", a)
	}
	b, _ := json.Marshal(a)
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (w *world) look(by string) view { w.t.Helper(); return w.lookAt(by, "canvas", nil) }

func (w *world) lookAt(by, core string, state any) view {
	w.t.Helper()
	q := object{"op": "look", "by": by, "core": core}
	if state != nil {
		q["state"] = state
	}
	v := into[view](w.t, w.do(q))
	for name, h := range v.Handles {
		if is, err := newHandle(h.Value, h.Parts...); err != nil || is.Name != name {
			w.t.Fatalf("%s is really %v", name, is)
		}
	}
	return v
}

type result struct {
	ID         string
	Act        int
	Done       map[string]any
	State      string
	Frame      string
	Failed     string
	Unresolved int
}

func act(by, core, frame string, value any, parts ...string) object {
	made := object{"value": value}
	if parts != nil {
		made["parts"] = parts
	}
	return object{"op": "act", "by": by, "core": core, "frame": frame, "made": made}
}

func (w *world) act(by, frame string, value any, parts ...string) result {
	w.t.Helper()
	return into[result](w.t, w.do(act(by, "canvas", frame, value, parts...)))
}

// does acts on what is there now, and has to come out as key.
func (w *world) does(key, by string, value any, parts ...string) result {
	w.t.Helper()
	r := w.act(by, w.look(by).State, value, parts...)
	if _, ok := r.Done[key]; !ok {
		w.t.Fatalf("%v: want %s, got %+v", value, key, r)
	}
	return r
}

func stroke(points ...float64) object {
	p := list{}
	for i := 0; i < len(points); i += 2 {
		p = append(p, list{points[i], points[i+1]})
	}
	return object{"points": p, "color": "#2159b3", "size": 4.0}
}

func erase(places ...string) object { return object{"erase": places} }
func undo(n int) object             { return object{"undo": n} }
func at(n int) string               { return fmt.Sprintf("#%d", n) }

func nameOf(value any, parts ...string) string {
	b, _ := json.Marshal(value) // whole numbers become as JSON has them
	v, err := decode(b)
	if err != nil {
		panic(err)
	}
	return handle(v, parts...).Name
}

func same(t testing.TB, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s:\n got %v\nwant %v", what, got, want)
	}
}

func (w *world) data() []byte {
	w.t.Helper()
	data, err := os.ReadFile(w.path)
	w.must(err)
	return data
}

func entriesOf(t testing.TB, data []byte) (out []*Entry) {
	t.Helper()
	if _, err := scan(data, func(e *Entry) error { out = append(out, e); return nil }); err != nil {
		t.Fatal(err)
	}
	return out
}

func logOf(t testing.TB, data []byte) *Log {
	t.Helper()
	l, _, err := readLog(data)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

type verdict struct {
	Checked, Differ, Broken int
	Open                    []int
	lines                   []object
}

func check(t testing.TB, path string, programs *Programs) verdict {
	t.Helper()
	before, _ := os.ReadFile(path)
	var out bytes.Buffer
	good, err := verify(path, programs, &out)
	if err != nil {
		t.Fatal(err)
	}
	var v verdict
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	for _, line := range lines[:len(lines)-1] {
		var o object
		json.Unmarshal([]byte(line), &o)
		v.lines = append(v.lines, o)
	}
	json.Unmarshal([]byte(lines[len(lines)-1]), &v)
	if good != (v.Differ+v.Broken == 0) {
		t.Fatal("verify says two things")
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Fatal("verify changed the log")
	}
	return v
}

func (w *world) verifies() verdict {
	w.t.Helper()
	v := check(w.t, w.path, &Programs{})
	if v.Differ+v.Broken > 0 {
		w.t.Fatalf("verify: %+v", v)
	}
	return v
}

func folder(t testing.TB, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func grantsFile(t testing.TB, rows ...object) string {
	t.Helper()
	b, _ := json.Marshal(rows)
	return filepath.Join(folder(t, map[string]string{"grants": string(b)}), "grants")
}

// execSelf runs this program as somebody would by hand.
func execSelf(args ...string) *exec.Cmd {
	cmd := exec.Command(os.Args[0], args...)
	cmd.Env = append(os.Environ(), "SKAI3_TEST_CHILD=1")
	return cmd
}

func sum(b []byte) [32]byte { return sha256.Sum256(b) }
