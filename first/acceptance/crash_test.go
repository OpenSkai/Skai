package acceptance

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	f "first"
)

// A real second file, outside the engine, distinguishes an invoked effect
// from a synced intent. It is never consulted by recovery.
func crashConfig(path string) f.Config {
	return external(func(h f.H) f.H {
		file, err := os.OpenFile(path+".external", os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			panic(err)
		}
		defer file.Close()
		if _, err = file.WriteString("!"); err != nil {
			panic(err)
		}
		if err = file.Sync(); err != nil {
			panic(err)
		}
		return f.New("response")
	})
}
func crashRequest(core string) f.Request { return req("a", "work", core, 1, f.New("arg"), "target") }

func TestInterrupt(t *testing.T) {
	if path := os.Getenv("FIRST_CHILD_PATH"); path != "" {
		cfg := crashConfig(path)
		n := 0
		cfg.Hook = func(point string) {
			if point == os.Getenv("FIRST_BOUNDARY") {
				n++
				if fmt.Sprint(n) == os.Getenv("FIRST_N") {
					_ = syscall.Kill(os.Getpid(), syscall.SIGKILL)
					select {}
				}
			}
		}
		s := open(t, path, cfg)
		_, err := s.Do(crashRequest(os.Getenv("FIRST_ACTION")))
		t.Fatalf("missed hook, Do returned %v", err)
	}
	for _, core := range []string{"fill", "observe"} {
		points := []string{"before-write", "after-write", "after-sync"}
		if core == "observe" {
			points = append(points, "before-effect", "after-effect")
		}
		for _, point := range points {
			n := 1
			if core == "observe" && point != "before-effect" && point != "after-effect" {
				n = 2
			}
			for i := 1; i <= n; i++ {
				t.Run(fmt.Sprintf("%s-%s-%d", core, point, i), func(t *testing.T) { interrupt(t, core, point, i, false) })
				if point == "after-write" {
					t.Run(fmt.Sprintf("%s-loss-%d", core, i), func(t *testing.T) { interrupt(t, core, point, i, true) })
				}
			}
		}
	}
}
func interrupt(t *testing.T, core, point string, i int, lose bool) {
	name := point
	if lose {
		name = "loss"
	}
	path := pathFor(t, fmt.Sprintf("kill-%s-%s-%d", core, name, i))
	cfg := crashConfig(path)
	s := open(t, path, cfg)
	do(t, s, req("a", "seed", "fill", 0, f.New(1), "seed"), "ok")
	same(t, s.Close(), nil)
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestInterrupt$")
	cmd.Env = append(os.Environ(), "FIRST_CHILD_PATH="+path, "FIRST_ACTION="+core, "FIRST_BOUNDARY="+point, fmt.Sprintf("FIRST_N=%d", i))
	b, err := cmd.CombinedOutput()
	exit, ok := err.(*exec.ExitError)
	if !ok || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGKILL || ctx.Err() != nil {
		t.Fatalf("child: %v %s", err, b)
	}
	data, err := os.ReadFile(path)
	same(t, err, nil)
	if lose {
		// Simulate losing the newest unsynced batch, retaining all synced bytes.
		off := len(data) - 1
		for off > 0 && data[off-1] != '\n' {
			off--
		}
		same(t, os.Truncate(path, int64(off)), nil)
	}
	lines := 1 + i
	if point == "before-write" || lose {
		lines--
	}
	s = open(t, path, cfg)
	defer s.Close()
	same(t, s.At(), lines)
	status := "ok"
	if core == "observe" && lines == 2 {
		status = "uncertain"
	}
	r := do(t, s, crashRequest(core), status)
	same(t, do(t, s, crashRequest(core), status), r)
	want := ""
	if core == "observe" && (lines != 2 || point == "after-effect" || i == 2) {
		want = "!"
	}
	actual, err := os.ReadFile(path + ".external")
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	same(t, string(actual), want)
	if status == "ok" {
		same(t, len(s.Snapshot(s.At())), 2)
		if core == "observe" {
			same(t, r.Data, f.New("response"))
		}
	} else {
		same(t, len(s.Snapshot(s.At())), 1)
		same(t, s.At(), 2)
	}
	history(t, path)
}

func TestJournal(t *testing.T) {
	path := pathFor(t, "torn")
	cfg := f.Config{Cores: map[string]f.Core{"fill": fill}}
	s := open(t, path, cfg)
	if other, err := f.Open(path, cfg); err == nil {
		other.Close()
		t.Fatal("second writer")
	}
	var syncs int
	same(t, s.Close(), nil)
	cfg.Hook = func(point string) {
		if point == "after-sync" {
			syncs++
		}
	}
	s = open(t, path, cfg)
	q := req("a", "save", "fill", 0, f.New("123"), "k")
	saved := do(t, s, q, "ok")
	same(t, syncs, 1)
	same(t, s.Close(), nil)
	original, err := os.ReadFile(path)
	same(t, err, nil)
	same(t, os.WriteFile(path, append(original, []byte("{\"seq\":2")...), 0600), nil)
	s = open(t, path, cfg)
	same(t, do(t, s, q, "ok"), saved)
	same(t, s.Close(), nil)
	repaired, err := os.ReadFile(path)
	same(t, err, nil)
	same(t, string(repaired), string(original))
	bad := pathFor(t, "corrupt")
	original[0] = '!'
	same(t, os.WriteFile(bad, original, 0600), nil)
	if other, err := f.Open(bad, cfg); err == nil {
		other.Close()
		t.Fatal("accepted complete corrupt record")
	}
}
