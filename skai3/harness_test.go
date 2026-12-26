package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// The test binary doubles as the executable, so these tests drive real supervisor
// processes through stdin and stdout.
func TestMain(m *testing.M) {
	endsInTime()
	if len(os.Args) > 2 && os.Args[1] == "fake-studio" {
		fakeStudio(os.Args[2])
	}
	if len(os.Args) == 2 && os.Args[1] == "worker" { // it has no environment
		main()
	}
	if os.Getenv("SKAI3_TEST_CHILD") == "" {
		os.Exit(m.Run())
	}
	if op, n, ok := strings.Cut(os.Getenv("SKAI3_TEST_FAIL"), ":"); ok {
		left, _ := strconv.Atoi(n)
		wrapDisk = func(d disk) disk { return &failing{d, op, left} }
	}
	otherWorker(os.Getenv("SKAI3_TEST_WORKER"))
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

// world is one log, and at most one supervisor of it. Its peer is who is on stdin.
type world struct {
	*peer
	path     string
	flags    []string
	fail     string
	worker   string // a script to be its worker instead
	cmd      *exec.Cmd
	stdin    io.WriteCloser
	stdout   io.ReadCloser
	stderr   *locked
	ids      int
	sessions map[string]string // on stdin, by actor
	listens  net.Listener      // for each Studio that is started, if there is to be one
	kept     string            // where its log will be left
	env      []string          // of the supervisor, if not that of the tests
	quiet    bool              // too much happens to write down every line
	spec     string            // the sentence this is about
}

// peer is one connection to a supervisor.
type peer struct {
	t     testing.TB
	world *world
	in    io.Writer
	out   *bufio.Reader
	early map[string]object // answers that came before they were waited for
	views []view            // that came without being asked for
	mute  bool              // it does not answer pings
	pings []float64         // that were not answered
	heard []object          // every line, in order
	hello object            // what a Studio was told first
}

func newPeer(w *world, in io.Writer, out io.Reader) *peer {
	return &peer{t: w.t, world: w, in: in, out: bufio.NewReader(out), early: map[string]object{}}
}

// locked is a buffer that a process writes while a test reads it.
type locked struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (l *locked) Write(b []byte) (int, error) { l.mu.Lock(); defer l.mu.Unlock(); return l.b.Write(b) }
func (l *locked) String() string              { l.mu.Lock(); defer l.mu.Unlock(); return l.b.String() }

// newWorld leaves its log under name, if there is somewhere to leave it.
func newWorld(t testing.TB, name string, flags ...string) *world {
	t.Helper()
	w := &world{path: filepath.Join(t.TempDir(), "log"), flags: flags, spec: sentence(t.Name())}
	w.peer = &peer{t: t, world: w}
	if name != "" {
		w.kept = name + ".log"
	}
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

// start gives the human, the AI and a third a grant to edit the canvas, unless there are others.
func start(t testing.TB, name string, flags ...string) *world {
	t.Helper()
	if !slices.Contains(flags, "-grants") {
		flags = append(flags, "-grants", grantsFile(t, editors()...))
	}
	w := newWorld(t, name, flags...)
	w.start()
	return w
}

func (w *world) start(more ...string) {
	w.t.Helper()
	args := append(append([]string{"-log", w.path}, more...), w.flags...)
	w.cmd = exec.Command(os.Args[0], args...)
	w.cmd.Env = append(os.Environ(), "SKAI3_TEST_CHILD=1", "SKAI3_TEST_FAIL="+w.fail, "SKAI3_TEST_WORKER="+w.worker)
	if w.env != nil {
		w.cmd.Env = w.env
	}
	w.stderr = &locked{}
	w.cmd.Stderr = w.stderr
	w.cmd.WaitDelay = 200 * time.Millisecond // a Studio that is left behind has it too
	w.stdin, _ = w.cmd.StdinPipe()
	w.stdout, _ = w.cmd.StdoutPipe()
	w.peer = newPeer(w, w.stdin, w.stdout)
	w.sessions = map[string]string{}
	w.must(w.cmd.Start())
	w.wrote("start", object{"arguments": args, "files": given(args), "worker instead": w.worker, "disk that fails": w.fail}, nil)
}

// given is what is in the files that these arguments name.
func given(args []string) object {
	files := object{}
	for i, arg := range args[:len(args)-1] {
		switch arg {
		case "-studio":
			return files
		case "-grants":
			b, _ := os.ReadFile(args[i+1])
			files[args[i+1]] = string(b)
		case "-cores":
			paths, _ := filepath.Glob(filepath.Join(args[i+1], "*"))
			for _, path := range paths {
				b, _ := os.ReadFile(path)
				files[path] = string(b)
			}
		}
	}
	return files
}

func (w *world) must(err error) {
	w.t.Helper()
	if err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) stop() {
	w.t.Helper()
	w.stdin.Close()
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
	w.stdin.Close()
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

func (p *peer) raw(line string) { io.WriteString(p.in, line+"\n") }

func (p *peer) ask(q object) string {
	if q["id"] == nil {
		q["id"] = p.world.newID()
	}
	line, err := json.Marshal(q)
	p.world.must(err)
	p.raw(string(line))
	return q["id"].(string)
}

// line reads the next line of any kind, or nil once the other side is gone.
func (p *peer) line() object {
	p.t.Helper()
	line, err := p.out.ReadBytes('\n')
	if err != nil {
		return nil
	}
	var a object
	if err := json.Unmarshal(line, &a); err != nil {
		p.t.Fatalf("bad answer %q", line)
	}
	p.heard = append(p.heard, a)
	return a
}

// next reads the next answer, or nil once the supervisor is gone. Views that come without
// being asked for are kept, and pings are answered.
func (p *peer) next() object {
	p.t.Helper()
	for {
		a := p.line()
		if a == nil {
			return nil
		}
		if _, is := a["id"]; is {
			return a
		}
		p.unasked(a)
	}
}

func (p *peer) unasked(a object) {
	p.t.Helper()
	if ping, is := a["ping"]; is {
		if p.mute {
			p.pings = append(p.pings, ping.(float64))
			return
		}
		p.raw(fmt.Sprintf(`{"op":"pong","ping":%v}`, ping))
		return
	}
	p.world.wrote("a view that was not asked for", nil, a)
	p.views = append(p.views, viewOf(p.t, a))
}

// wait gives the answer to one id, whatever comes before it.
func (p *peer) wait(id string) object {
	p.t.Helper()
	for p.early[id] == nil {
		a := p.next()
		if a == nil {
			return nil
		}
		p.early[a["id"].(string)] = a
	}
	a := p.early[id]
	delete(p.early, id)
	return a
}

func (p *peer) do(q object) object {
	p.t.Helper()
	a := p.wait(p.ask(q))
	if a == nil {
		p.t.Fatalf("no answer to %v: %s", q, p.world.stderr)
	}
	p.world.wrote(fmt.Sprint(q["op"]), q, a)
	return a
}

func (p *peer) fails(q object, why string) {
	p.t.Helper()
	before := p.stats()
	a := p.do(q)
	text, _ := a["error"].(string)
	if text == "" || !strings.Contains(text, why) || len(a) != 2 {
		p.t.Fatalf("%v: want an error about %q, got %v", q, why, a)
	}
	same(p.t, "the log after an error", p.stats(), before)
}

func (p *peer) stats() object {
	p.t.Helper()
	a := p.wait(p.ask(object{"op": "stats"}))
	if a == nil {
		p.t.Fatalf("no stats: %s", p.world.stderr)
	}
	delete(a, "id")
	return a
}

// session is the one of this actor on stdin. It is opened if there is none.
func (w *world) session(by string) string {
	w.t.Helper()
	if w.sessions[by] == "" {
		w.sessions[by], _ = w.do(object{"op": "open", "by": by})["session"].(string)
		if w.sessions[by] == "" {
			w.t.Fatal("no session")
		}
	}
	return w.sessions[by]
}

type content struct {
	Value any
	Parts []string
}

type view struct {
	View    int
	Session string
	Core    string
	State   string
	Base    *int
	Places  []placed
	Mine    []int
	Handles map[string]content
}

// placed is [place, handle or null, rank].
type placed struct {
	place, handle string
	rank          int
}

func (p *placed) UnmarshalJSON(b []byte) error {
	var row []any
	if err := json.Unmarshal(b, &row); err != nil {
		return err
	}
	if len(row) != 3 {
		return fmt.Errorf("a place is said as %s", b)
	}
	p.place = row[0].(string)
	p.handle, _ = row[1].(string)
	p.rank = int(row[2].(float64))
	return nil
}

func (v view) at(place string) string {
	for _, p := range v.Places {
		if p.place == place {
			return p.handle
		}
	}
	return ""
}

func (v view) names() []string {
	out := []string{}
	for _, p := range v.Places {
		out = append(out, p.place)
	}
	return out
}

func (v view) pairs() [][2]string {
	out := [][2]string{}
	for _, p := range v.Places {
		out = append(out, [2]string{p.place, p.handle})
	}
	return out
}

// shows is what a view shows, whichever view of it this is.
func (v view) shows() view {
	v.View, v.Session, v.Base = 0, "", nil
	return v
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
	return w.looks(object{"session": w.session(by), "core": core, "state": state})
}

// looks asks for a view.
func (p *peer) looks(q object) view {
	p.t.Helper()
	q["op"] = "look"
	return viewOf(p.t, p.do(q))
}

func viewOf(t testing.TB, a object) view {
	t.Helper()
	v := into[view](t, a)
	if v.View == 0 || v.State == "" || len(a) < 8 {
		t.Fatalf("this is not a view: %v", a)
	}
	for name, h := range v.Handles {
		if is, err := newHandle(h.Value, h.Parts...); err != nil || is.Name != name {
			t.Fatalf("%s is really %v", name, is)
		}
	}
	for i, p := range v.Places {
		if i > 0 && p.rank <= v.Places[i-1].rank {
			t.Fatalf("places are not in the order of their ranks: %v", v.Places)
		}
	}
	return v
}

type result struct {
	ID         string
	Act        int
	Done       map[string]any
	State      string
	Failed     string
	Unresolved int
}

// act is a request to act from a view.
func act(by string, v view, value any, parts ...string) object {
	made := object{"value": value}
	if parts != nil {
		made["parts"] = parts
	}
	return object{"op": "act", "session": v.Session, "delivery": v.View, "core": v.Core, "by": by, "scene": sceneFrom(v), "made": made}
}

// sceneFrom is a scene in which a view was shown, and some requests were pending.
func sceneFrom(v view, pending ...string) object {
	return object{"value": object{"scene": object{"view": list{1.0, 0.0, 0.0}, "brush": object{"size": 4.0}}, "pending": texts(pending)},
		"parts": list{v.State}}
}

func (p *peer) act(by string, v view, value any, parts ...string) result {
	p.t.Helper()
	return into[result](p.t, p.do(act(by, v, value, parts...)))
}

// does acts on what is there now, and has to come out as key.
func (w *world) does(key, by string, value any, parts ...string) result {
	w.t.Helper()
	r := w.act(by, w.look(by), value, parts...)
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
	Stopped, Inconclusive   int
	Open                    []int
	code                    int
	lines                   []object
}

func check(t testing.TB, path string, cores runner) verdict {
	t.Helper()
	before, _ := os.ReadFile(path)
	var out bytes.Buffer
	var v verdict
	var err error
	if v.code, err = verify(path, cores, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	for _, line := range lines[:len(lines)-1] {
		var o object
		json.Unmarshal([]byte(line), &o)
		v.lines = append(v.lines, o)
	}
	json.Unmarshal([]byte(lines[len(lines)-1]), &v)
	if (v.code == 1) != (v.Differ+v.Broken > 0) {
		t.Fatal("verify says two things")
	}
	if after, _ := os.ReadFile(path); !bytes.Equal(before, after) {
		t.Fatal("verify changed the log")
	}
	return v
}

// again checks a log with a worker of its own.
func again(t testing.TB, path string) verdict {
	t.Helper()
	cores := newCores(contract)
	defer cores.stop()
	return check(t, path, cores)
}

func (w *world) verifies() verdict {
	w.t.Helper()
	v := again(w.t, w.path)
	if v.Differ+v.Broken > 0 {
		w.t.Fatalf("verify: %+v", v)
	}
	w.wrote("verify", w.kept, object{"lines": v.lines, "checked": v.Checked, "differ": v.Differ, "broken": v.Broken, "stopped": v.Stopped, "inconclusive": v.Inconclusive, "open": v.Open})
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

// editors may all change what others left on the canvas.
func editors() []object {
	return []object{edits("human", "canvas"), edits("ai", "canvas"), edits("third", "canvas")}
}

func edits(actor, core string) object { return object{"actor": actor, "edit": core} }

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
