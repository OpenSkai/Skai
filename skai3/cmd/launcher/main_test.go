package launcher

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"io"
	"slices"
	"time"

	"os"
	"path/filepath"
	"testing"
)

func TestStudioLifecycle(t *testing.T) {
	for _, tc := range []struct {
		name, script string
		code         int
	}{
		{"clean", `printf 'Q\000\000\000\002{}' >&3; exit 0`, 0},
		{"disconnect", "exec 3>&-; exit 17", 17},
		{"signal", "kill -KILL $$", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "Studio")
			script := "#!/bin/sh\n[ $# = 1 ] && [ -n \"$1\" ] && [ -p /dev/fd/3 ] && [ -p /dev/fd/4 ] || exit 89\n" + tc.script + "\n"
			if err := os.WriteFile(path, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			engine := &fakeEngine{}
			if code, err := Run(engine, path); err != nil || code != tc.code {
				t.Fatalf("exit %d, %v; want %d", code, err, tc.code)
			}
			want := 4
			if tc.code == 0 {
				want = 1
				if !slices.Contains(engine.events, "close") {
					t.Fatal(engine.events)
				}
			}
			if engine.launches != want || engine.id != want {
				t.Fatalf("launches %d, full views %d, want %d", engine.launches, engine.id, want)
			}

		})
	}
}

func TestMissingStudio(t *testing.T) {
	if _, err := Run(&fakeEngine{}, filepath.Join(t.TempDir(), "Studio")); err == nil {
		t.Fatal("missing executable reported success")
	}
}

type fakeEngine struct {
	events   []string
	launches int
	id       int
	large    bool
}

func (e *fakeEngine) Launch(path string) (string, int, error) {
	e.launches++
	return fmt.Sprint(e.launches), e.launches, nil
}
func (e *fakeEngine) Outcome(launch, pid int, failure string) error { return nil }
func (e *fakeEngine) Observe(session, kind, detail string) error {
	e.events = append(e.events, kind)
	return nil
}
func (e *fakeEngine) Prepare(session string) (int, []byte, error) {
	e.id++
	if e.large {
		return e.id, make([]byte, 2<<20), nil
	}
	return e.id, []byte(fmt.Sprintf(`{"delivery":%d}`, e.id)), nil
}
func (e *fakeEngine) Installed(session string, delivery int) error {
	e.events = append(e.events, fmt.Sprintf("installed%d", delivery))
	return nil
}
func (e *fakeEngine) Act(session string, raw []byte, outstanding int) ([]byte, int, []byte, int, error) {
	e.events = append(e.events, "act")
	return []byte(`{}`), 0, nil, 0, nil
}

// Child helper for both scenarios. It speaks the actual wire protocol on inherited pipes.
func TestPeer(t *testing.T) {
	mode := os.Getenv("LAUNCHER_TEST_MODE")
	if mode == "" {
		return
	}
	time.AfterFunc(14*time.Second, func() { os.Exit(97) })
	input, output := os.NewFile(4, "views"), os.NewFile(3, "actions")
	send := func(kind byte, data []byte) {
		if err := (frame{kind: kind, data: data}).write(output); err != nil {
			t.Fatal(err)
		}
	}
	if mode == "blocked" {
		time.Sleep(100 * time.Millisecond)
		send('A', []byte("{}"))
		time.Sleep(5 * time.Second)
	}
	var views [][]byte
	var recovered, answered bool
	for {
		var h [5]byte
		if _, err := io.ReadFull(input, h[:]); err != nil {
			t.Fatal(err)
		}
		body := make([]byte, binary.BigEndian.Uint32(h[1:]))
		if _, err := io.ReadFull(input, body); err != nil {
			t.Fatal(err)
		}
		switch h[0] {
		case 'H':
			send('H', body)
			recovered = true
		case 'A':
			answered = true
		case 'V':
			views = append(views, body)
			if mode == "blocked" && len(views) == 1 {
				if len(body) != 2<<20 {
					t.Fatal("partial frame")
				}
				send('I', []byte(`{"session":"1","delivery":1}`))
			}
		case 'S':
			if string(body) == `{"status":"stalled"}` {
				if len(views) != 4 || !bytes.Equal(views[0], views[1]) || !bytes.Equal(views[2], views[3]) || bytes.Equal(views[0], views[2]) {
					t.Fatal("retry mismatch")
				}
				send('I', []byte(`{"session":"1","delivery":1}`))
				send('I', []byte(`{"session":"wrong","delivery":2}`))
				send('I', []byte(`{"session":"1","delivery":2}`))
			} else if mode == "lost" && string(body) == `{"status":"recovered"}` {
				send('Q', []byte("{}"))
				return
			}
		}
		if mode == "blocked" && answered && recovered && len(views) >= 2 {
			send('Q', []byte("{}"))
			return
		}
	}
}

func TestTransport(t *testing.T) {
	for _, mode := range []string{"blocked", "lost"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			exe, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "Studio")
			script := fmt.Sprintf("#!/bin/sh\nexport LAUNCHER_TEST_MODE=%s\nexec %q -test.run=^TestPeer$\n", mode, exe)
			if err := os.WriteFile(path, []byte(script), 0700); err != nil {
				t.Fatal(err)
			}
			e := &fakeEngine{large: mode == "blocked"}
			code, clean, err := launch(e, path, nil)
			if err != nil || code != 0 || !clean {
				t.Fatalf("exit %d clean %v err %v events %v", code, clean, err, e.events)
			}
			want := []string{"stall", "installed2", "recovery", "close", "exit"}
			if e.large {
				want = []string{"act", "heartbeat-failure", "installed1", "recovery", "close", "exit"}
			}
			if !slices.Equal(e.events, want) {
				t.Fatalf("events %v want %v", e.events, want)
			}
		})
	}
}

func TestRejectBeforeBody(t *testing.T) {
	for _, h := range [][]byte{{'A', 0, 16, 0, 0}, {'H', 0, 0, 4, 0}, {'Z', 255, 255, 255, 255}} {
		if err := readFrame(bytes.NewReader(h)).err; err == nil || err == io.EOF {
			t.Fatalf("header %v: %v", h, err)
		}
	}
}

func TestHeartbeatWarning(t *testing.T) {
	var shown, dismissed int
	p := page{engine: &fakeEngine{}, showWarning: func() func() {
		shown++
		return func() { dismissed++ }
	}}
	now := time.Now()
	for i := 1; i <= 5; i++ {
		if err := p.timer(now, true); err != nil {
			t.Fatal(err)
		}
		if i <= 3 && (shown != 0 || p.status != nil) {
			t.Fatal("premature warning")
		}
		now = now.Add(time.Second)
	}
	if shown != 1 || dismissed != 0 {
		t.Fatalf("shown %d dismissed %d", shown, dismissed)
	}
	p.sent('H')
	if f := p.next(); f.kind != 'S' || string(f.data) != `{"status":"unresponsive"}` {
		t.Fatalf("warning frame %v", f)
	}
	p.sent('S')
	p.stalled = true
	if err := p.receive(frame{kind: 'H', data: []byte(`{"tick":1}`)}); err != nil {
		t.Fatal(err)
	}
	if dismissed != 0 || p.status != nil {
		t.Fatal("stale heartbeat cleared warning")
	}
	if err := p.receive(frame{kind: 'H', data: []byte(`{"tick":5}`)}); err != nil {
		t.Fatal(err)
	}
	if dismissed != 1 || string(p.status) != `{"status":"stalled"}` {
		t.Fatal("heartbeat recovery hid delivery stall")
	}
	if err := p.installed(); err != nil {
		t.Fatal(err)
	}
	if string(p.status) != `{"status":"recovered"}` {
		t.Fatal("missing recovery")
	}
	p.dismissWarning()
	if dismissed != 1 {
		t.Fatal("warning dismissed twice")
	}
}

// A live peer blocked in its read loop needs an EOF to enter recovery.
// A disconnect alone must not return from serve before Wait reports exit.
func TestFatalDisconnect(t *testing.T) {
	requests, clientWrite, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer clientWrite.Close()
	defer requests.Close()
	clientRead, replies, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer clientRead.Close()
	defer replies.Close()
	engine := &fakeEngine{}
	p := page{engine: engine, session: "peer"}
	exited := make(chan error, 1)
	result := make(chan error, 1)
	go func() { result <- p.serve(requests, replies, exited) }()
	if _, err := clientWrite.Write([]byte("X0000")); err != nil {
		t.Fatal(err)
	}
	clientRead.SetReadDeadline(time.Now().Add(3 * time.Second))
	_, err = io.Copy(io.Discard, clientRead)
	if err != nil {
		t.Fatal("reply pipe stayed open", err)
	}
	select {
	case <-result:
		t.Fatal("premature exit")
	default:
	}
	exited <- nil
	select {
	case err := <-result:
		if err != nil || !slices.Contains(engine.events, "disconnect") {
			t.Fatal(err, engine.events)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("supervisor hung after disconnect")
	}
}
