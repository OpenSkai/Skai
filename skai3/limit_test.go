package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"
)

// testLimit is how long any process of a test may live. It is a little more than check.sh
// gives the tests themselves, which then say which one was running.
const testLimit = 3 * time.Minute

// endsInTime gives this process a limit of its own, whichever of the test's processes it is. The
// tests run in a process group made for them, and everything they start is in it. So whoever
// reaches a limit ends all of it, also if whoever started it is long gone.
func endsInTime() {
	limit := testLimit
	if d, err := time.ParseDuration(os.Getenv("SKAI3_TEST_LIMIT")); err == nil {
		limit = d
	}
	if os.Getenv("SKAI3_TEST_GROUP") != "" || len(os.Args) > 1 && (os.Args[1] == "worker" || os.Args[1] == "fake-studio") {
		time.AfterFunc(limit, func() { _ = syscall.Kill(0, syscall.SIGKILL) })
		return
	}
	cmd := exec.Command(os.Args[0], os.Args[1:]...)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	cmd.Env = append(os.Environ(), "SKAI3_TEST_GROUP=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	end := func() { _ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	asked := make(chan os.Signal, 1)
	signal.Notify(asked, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	go func() { <-asked; end() }()
	time.AfterFunc(limit, end)
	_ = cmd.Wait() // its state says it all
	end()          // of what it left behind
	if !cmd.ProcessState.Exited() {
		fmt.Fprintln(os.Stderr, "the tests were ended:", cmd.ProcessState)
		os.Exit(1)
	}
	os.Exit(cmd.ProcessState.ExitCode())
}

// TestHangs is what the next test starts: a supervisor, its worker, a Studio and a command, and
// a test that never ends.
func TestHangs(t *testing.T) {
	if os.Getenv("SKAI3_TEST_HANGS") == "" {
		t.Skip("TestTheLimitEndsEverything runs it")
	}
	w := withStudio(t, "", "-grants", grantsFile(t, object{"actor": "ai", "name": "sleep", "command": []string{"/bin/sleep", "100"}}))
	w.studio()
	w.ask(w.outbox("ai", object{"send": 1.0, "to": "sleep"}))
	within(t, 5*time.Second, "the command runs", func() bool { return len(members(syscall.Getpgrp())) >= 5 })
	fmt.Println("group", syscall.Getpgrp())
	select {}
}

// members are the processes of a group, this one and those that started it too.
func members(group int) []string {
	out, _ := exec.Command("/usr/bin/pgrep", "-a", "-g", fmt.Sprint(group)).Output()
	return strings.Fields(string(out))
}

func TestTheLimitEndsEverything(t *testing.T) {
	for _, parentKilled := range []bool{false, true} {
		t.Run(fmt.Sprintf("parent-killed=%v", parentKilled), func(t *testing.T) {
			t.Parallel()
			cmd := exec.Command(os.Args[0], "-test.run", "^TestHangs$")
			cmd.Env = append(os.Environ(), "SKAI3_TEST_GROUP=", "SKAI3_RUNS=", "SKAI3_LOGS=", "SKAI3_TEST_HANGS=1", "SKAI3_TEST_LIMIT=6s")
			out, _ := cmd.StdoutPipe()
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			in, group := bufio.NewReader(out), 0
			for group == 0 {
				line, err := in.ReadString('\n')
				if err != nil {
					t.Fatal(err)
				}
				_, _ = fmt.Sscanf(line, "group %d", &group)
			}
			if n := len(members(group)); n < 5 {
				t.Fatalf("only %d processes", n)
			}
			if parentKilled {
				cmd.Process.Kill()
			}
			within(t, 20*time.Second, "all of it has ended", func() bool { return errors.Is(syscall.Kill(-group, 0), syscall.ESRCH) })
			if err := cmd.Wait(); err == nil {
				t.Fatal("it exited with 0")
			}
		})
	}
}
