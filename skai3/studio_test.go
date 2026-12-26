package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// fakeStudio is a Studio that does what a test tells it: it passes on every line in both
// directions, but for those that start with a "!".
func fakeStudio(address string) {
	conn, err := net.Dial("tcp", address)
	if err != nil {
		os.Exit(9)
	}
	reads, writes := os.NewFile(3, "reads"), os.NewFile(4, "writes")
	var deaf, shut atomic.Bool
	go func() {
		buffer := make([]byte, 1<<16)
		for !deaf.Load() {
			n, err := reads.Read(buffer)
			conn.Write(buffer[:n])
			if err != nil {
				if !shut.Load() {
					os.Exit(0) // the supervisor is gone
				}
				return
			}
		}
	}()
	in := bufio.NewReader(conn)
	for {
		line, err := in.ReadString('\n')
		if err != nil {
			os.Exit(0) // the test is over
		}
		command, more, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch command {
		case "!exit":
			code, _ := strconv.Atoi(more)
			os.Exit(code)
		case "!deaf":
			deaf.Store(true)
		case "!shut":
			shut.Store(true)
			reads.Close()
			writes.Close()
		default:
			io.WriteString(writes, line)
		}
	}
}

// withStudio is a world in which Studio is started, and waits for the test.
func withStudio(t testing.TB, name string, flags ...string) *world {
	t.Helper()
	w := withStudioNotStarted(t, name, flags...)
	w.start()
	return w
}

func withStudioNotStarted(t testing.TB, name string, flags ...string) *world {
	t.Helper()
	w := newWorld(t, name)
	var err error
	w.listens, err = net.Listen("tcp", "127.0.0.1:0")
	w.must(err)
	t.Cleanup(func() { w.listens.Close() })
	w.flags = append(flags, "-studio", os.Args[0], "fake-studio", w.listens.Addr().String())
	return w
}

// studio is the next Studio that is started.
func (w *world) studio() *peer {
	w.t.Helper()
	w.listens.(*net.TCPListener).SetDeadline(time.Now().Add(20 * time.Second))
	conn, err := w.listens.Accept()
	if err != nil {
		w.t.Fatalf("no Studio came: %v: %s", err, w.stderr)
	}
	w.t.Cleanup(func() { conn.Close() })
	p := newPeer(w, conn, conn)
	if p.hello = p.line(); p.hello == nil {
		return w.studio() // one whose supervisor was killed as it came
	}
	if p.hello["session"] == nil || p.hello["actor"] == nil || len(p.hello) != 3 || !isIdentity(p.hello["log"].(string)) {
		w.t.Fatalf("this is not what a Studio is told first: %v", p.hello)
	}
	w.wrote("a Studio is told", nil, p.hello)
	return p
}

func (p *peer) session() string { return p.hello["session"].(string) }

// looksAt asks for a view of the canvas, or of another core.
func (p *peer) looksAt(core string) view {
	p.t.Helper()
	return p.looks(object{"session": p.session(), "core": core})
}

// says is what is recorded of every Studio, in order: what was seen of it, what was done to
// it, and what came out of it.
func (w *world) says() []string {
	w.t.Helper()
	l := logOf(w.t, w.data())
	out := []string{}
	for _, c := range l.crossings {
		k := kind(l.handles[c.F])
		if c.Of != 0 {
			k = kind(l.handles[l.at(c.Of).F])
		}
		z := l.handles[c.Z]
		switch {
		case k == "watch":
			out = append(out, z.str("saw"))
		case k == "studio" && c.Of == 0:
			out = append(out, "start")
		case k == "studio" || k == "terminate" && c.Of != 0:
			b, _ := encode(z.Value)
			out = append(out, string(b))
		case k == "terminate":
			out = append(out, "terminate")
		}
	}
	w.wrote("what the log has of Studio", w.kept, out)
	return out
}

func within(t testing.TB, d time.Duration, what string, is func() bool) {
	t.Helper()
	for end := time.Now().Add(d); !is(); time.Sleep(2 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("not within %v: %s", d, what)
		}
	}
}

func TestS29StartedAgain(t *testing.T) {
	w := withStudio(t, "s29-started-again")
	var before *peer
	for i := range 4 {
		p := w.studio()
		if i > 0 && (p.session() == before.session() || p.hello["log"] != before.hello["log"]) {
			t.Fatalf("%v, then %v", before.hello, p.hello)
		}
		v := p.looksAt("canvas")
		same(t, "a full look", []any{v.Base, len(v.Places)}, []any{(*int)(nil), i})
		p.act("human", v, stroke(1, 1, 2, float64(i)))
		p.raw("!exit 1")
		before = p
	}
	same(t, "how it ended", w.ends(), 1)
	one := []string{"start", "disconnected", `{"exit":1}`}
	same(t, "what is recorded", w.says(), append(append(append(append([]string{}, one...), one...), one...), one...))
	if !strings.Contains(w.stderr.String(), "4 times") {
		t.Fatal(w.stderr)
	}
	same(t, "open", len(w.verifies().Open), 0)
}

func TestS30ClosesItsPipesAndStays(t *testing.T) {
	w := withStudio(t, "s30-closes-its-pipes-and-stays")
	p := w.studio()
	begin := time.Now()
	p.raw("!shut")
	again := w.studio() // it is started again once the first has exited
	if took := time.Since(begin); took < 2*time.Second || took > 5*time.Second {
		t.Fatalf("it was killed after %v", took)
	}
	again.do(object{"op": "close"})
	again.raw("!exit 0")
	same(t, "how it ended", w.ends(), 0)
	same(t, "what is recorded", w.says(), []string{"start", "disconnected", "terminate", `{"signalled":true}`, `{"signal":"SIGKILL"}`,
		"start", "disconnected", `{"exit":0}`})
	w.verifies()
}

func TestS31StudioStopsReading(t *testing.T) {
	w := withStudio(t, "s31-studio-stops-reading")
	p := w.studio()
	p.reports(p.follows("canvas"))
	v := w.look("ai")
	quick := func() time.Duration {
		begin := time.Now()
		for i := range 50 {
			v = w.look("ai")
			w.act("ai", v, stroke(1, 1, 2, float64(i)))
		}
		return time.Since(begin)
	}
	w.quiet = true
	before := quick()
	p.raw("!deaf")
	line := `{"id":"x","op":"look","core":"canvas","session":"` + p.session() + `"}`
	go func() {
		for range 5000 { // until our own writes are held up
			p.raw(line)
		}
	}()
	time.Sleep(300 * time.Millisecond)
	after := quick()
	w.quiet = false
	w.wrote("100 looks and acts, before and after", nil, object{"before ms": ms(before), "after ms": ms(after)})
	if after > 3*before+time.Second/4 {
		t.Fatalf("%v, and %v once Studio does not read", before, after)
	}
	views := 0
	l := logOf(t, w.data())
	for _, c := range l.crossings {
		if c.F == look.Name && c.Session == p.session() {
			views++
		}
	}
	if views < maxAnswers || views > 4000 {
		t.Fatalf("%d looks were taken from it", views)
	}
}

func TestS32Silent(t *testing.T) {
	w := withStudio(t, "s32-silent", "-test-ping", "50ms", "-test-silent", "150ms")
	p := w.studio()
	p.mute = true
	saw := func(want ...string) func() bool {
		return func() bool {
			l := logOf(t, w.data())
			got := []string{}
			for _, c := range l.crossings {
				if c.F == watch.Name {
					got = append(got, l.handles[c.Z].str("saw"))
				}
			}
			return fmt.Sprint(got) == fmt.Sprint(want)
		}
	}
	within(t, 5*time.Second, "silent", saw("silent"))
	time.Sleep(300 * time.Millisecond)
	if !saw("silent")() {
		t.Fatal("it is seen once, and left alone")
	}
	if !strings.Contains(w.stderr.String(), "silent") {
		t.Fatal(w.stderr)
	}
	p.unasked(p.line()) // the ping, which it answers now
	p.mute = false
	p.raw(fmt.Sprintf(`{"op":"pong","ping":%v}`, p.pings[0]))
	within(t, 5*time.Second, "back", saw("silent", "back"))
	for range 5 { // it answers, so nothing more is seen
		p.unasked(p.line())
	}
	p.mute = true
	within(t, 5*time.Second, "silent again", saw("silent", "back", "silent"))
	p.mute = false
	p.raw(`{"id":"z","op":"stats"}`) // anything will do
	same(t, "a request is answered", p.wait("z")["id"], any("z"))
	within(t, 5*time.Second, "back again", saw("silent", "back", "silent", "back"))
	p.do(object{"op": "close"})
	p.raw("!exit 0")
	same(t, "how it ended", w.ends(), 0)
	w.says()
	w.verifies()
}

func TestS38ClosesAndStays(t *testing.T) {
	w := withStudio(t, "s38-closes-and-stays")
	p := w.studio()
	begin := time.Now()
	same(t, "the answer", p.do(object{"op": "close", "id": "c"}), object{"id": "c", "closed": true})
	if took := time.Since(begin); took > time.Second {
		t.Fatalf("it was answered after %v", took)
	}
	same(t, "how it ended", w.ends(), 1)
	if took := time.Since(begin); took < 2*time.Second || took > 5*time.Second {
		t.Fatalf("it ended after %v", took)
	}
	same(t, "what is recorded", w.says(), []string{"start", "terminate", `{"signalled":true}`, "disconnected", `{"signal":"SIGKILL"}`})
	w.verifies()
}

func TestS39CannotBeRun(t *testing.T) {
	w := newWorld(t, "s39-cannot-be-run", "-studio", "/no/such/program", "-log", "x")
	begin := time.Now()
	w.start()
	same(t, "how it ended", w.ends(), 1)
	if took := time.Since(begin); took > 5*time.Second {
		t.Fatal(took)
	}
	got := w.says()
	if len(got) != 2 || !strings.HasPrefix(got[1], `{"unrun":`) {
		t.Fatal(got)
	}
	if !strings.Contains(w.stderr.String(), "could not be run") {
		t.Fatal(w.stderr)
	}
	w.verifies()
}

// Closing is wanted, and ends with what Studio ended with.
func TestStudioCloses(t *testing.T) {
	for code, want := range map[int]int{0: 0, 3: 1} {
		w := withStudio(t, fmt.Sprintf("studio-closes-with-%d", code))
		p := w.studio()
		w.stdin.Close() // ends nothing
		v := p.looksAt("canvas")
		p.raw(fmt.Sprintf(`{"op":"installed","session":%q,"view":%d}`, p.session(), v.View))
		p.do(object{"op": "close"})
		p.raw(fmt.Sprintf("!exit %d", code))
		same(t, "how it ended", w.ends(), want)
		w.verifies()
		l := logOf(t, w.data())
		if !l.views[v.View].installed {
			t.Fatal("the report is not in the log")
		}
	}
}

// What still runs when Studio closes is waited for.
func TestClosingWaitsForCommands(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "gate")
	flags, count := runs(t, "ai", gate)
	w := withStudio(t, "closing-waits-for-commands", flags...)
	p := w.studio()
	id := w.ask(w.outbox("ai", object{"send": 1.0, "to": "post"}))
	within(t, 5*time.Second, "it runs", func() bool { return count() == 1 })
	p.do(object{"op": "close"})
	p.raw("!exit 0")
	within(t, 5*time.Second, "Studio has exited", func() bool { l := logOf(t, w.data()); return len(l.open()) == 1 })
	w.must(os.WriteFile(gate, nil, 0o644))
	a := w.wait(id)
	w.wrote("its answer", id, a)
	if a == nil || a["done"] == nil {
		t.Fatal(a)
	}
	same(t, "how it ended", w.ends(), 0)
	w.verifies()
}

// What Studio leaves behind may hold its pipes, and that holds up nothing.
func TestSomethingLeftBehind(t *testing.T) {
	w := newWorld(t, "something-left-behind", "-studio", "/bin/sh", "-c",
		`i=0; while [ $i -lt 200 ]; do echo '{"id":"a","op":"stats"}'; i=$((i+1)); done >&4; /bin/sleep 3 & exit 1`)
	begin := time.Now()
	w.start()
	same(t, "how it ended", w.ends(), 1)
	if took := time.Since(begin); took > 3*time.Second {
		t.Fatalf("it took %v", took)
	}
	same(t, "what is recorded", len(w.says()), 12)
	w.verifies()
}

// What Studio may not say, and what only it may.
func TestWhoMaySay(t *testing.T) {
	w := withStudio(t, "who-may-say", "-actor", "me")
	p := w.studio()
	same(t, "who it is for", p.hello["actor"], any("me"))
	p.fails(object{"op": "open", "by": "me"}, "session already")
	w.fails(object{"op": "close"}, "only Studio")
	w.fails(object{"op": "pong", "ping": 1}, "only Studio")
	v := p.looksAt("canvas")
	w.fails(object{"op": "look", "session": p.session(), "core": "canvas"}, "not a session of this connection")
	w.fails(act("me", v, stroke(1, 1, 2, 2)), "no session for me")
	w.session("me")
	w.act("me", v, stroke(1, 1, 2, 2)) // an act is checked against the log, not against what is connected
	p.fails(act("human", v, stroke(1, 1, 2, 2)), "no session for human")
}

// Studio writes, and is gone before it is read: what it said is taken, and then its end.
func TestLastWords(t *testing.T) {
	w := newWorld(t, "last-words", "-studio", "/bin/sh", "-c", `echo '{"id":"a","op":"stats"}' >&4; exit 1`)
	w.start()
	same(t, "how it ended", w.ends(), 1)
	same(t, "what is recorded", len(w.says()), 12)
	w.verifies()
}
