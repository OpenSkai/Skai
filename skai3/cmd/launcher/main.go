// Package launcher owns Studio's process and pipes. Only the event loop calls Engine.
package launcher

import (
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Resume completes a synced command on the event loop. A nil answer
// indicates suspension on a subsequent command in the same action.
type Resume func(outstanding int) (answer []byte, delivery int, view []byte, err error)
type Engine interface {
	Launch(path string) (session string, launch int, err error)
	Outcome(launch, pid int, failure string) error
	Observe(session, kind, detail string) error
	Prepare(session string) (delivery int, view []byte, err error)
	Installed(session string, delivery int) error
	Act(session string, raw []byte, outstanding int) (answer []byte, delivery int, view []byte, implicitReceipt int, err error)
}

func Run(e Engine, path string) (int, error) {
	return RunWithWarning(e, path, nil)
}

// RunWithWarning calls show once per heartbeat outage. It must return
// immediately with a dismissal function, or nil if no alert was shown.
func RunWithWarning(e Engine, path string, show func() func()) (int, error) {
	for attempt := 0; ; attempt++ {
		code, clean, err := launch(e, path, show)
		if err != nil || code == 0 || clean || attempt == 3 {
			return code, err
		}
	}
}

func launch(e Engine, path string, show func() func()) (int, bool, error) {
	requests, write, err := os.Pipe()
	if err != nil {
		return 1, false, err
	}
	defer requests.Close()
	defer write.Close()
	read, replies, err := os.Pipe()
	if err != nil {
		return 1, false, err
	}
	defer replies.Close()
	defer read.Close()
	session, start, err := e.Launch(path)
	if err != nil {
		return 1, false, err
	}
	cmd := exec.Command(path, session)
	cmd.ExtraFiles = []*os.File{write, read}
	cmd.Stderr = os.Stderr
	cmd.Env = []string{}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "SKAI_LOG=") && !strings.HasPrefix(v, "SKAI_V2_LOG=") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	if err = cmd.Start(); err != nil {
		return 1, false, errors.Join(err, e.Outcome(start, 0, err.Error()))
	}
	write.Close()
	read.Close()
	pid := cmd.Process.Pid
	log.Printf("studio=%d started", pid)
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	p := page{engine: e, session: session, pid: pid, showWarning: show}
	defer p.dismissWarning()
	if err = e.Outcome(start, pid, ""); err == nil {
		err = p.serve(requests, replies, exited)
	}
	// On a failed commit stop all dispatch and close the pipes. Studio observes
	// loss of its supervisor even if the result of the last sync is unknown.
	requests.Close()
	replies.Close()
	if !p.waited {
		p.waitErr = <-exited
	}
	if cmd.ProcessState == nil {
		return 1, false, errors.Join(err, p.waitErr)
	}
	code := cmd.ProcessState.ExitCode()
	log.Printf("studio=%d studio_exit=%d (%s)", pid, code, cmd.ProcessState)
	if err == nil {
		err = e.Observe(session, "exit", fmt.Sprintf("pid=%d %s", pid, cmd.ProcessState))
	}
	if code < 0 {
		code = 1
	}
	return code, p.quit, err
}

func (p *page) observe(kind, detail string) error {
	log.Printf("studio=%d %s %s", p.pid, kind, detail)
	return p.engine.Observe(p.session, kind, detail)
}

func (p *page) serve(requests, replies *os.File, exited <-chan error) error {
	done := make(chan struct{})
	defer close(done)
	in := make(chan frame)
	out := make(chan frame)
	written := make(chan error, 1)
	go readLoop(requests, in, done)
	go writeLoop(replies, out, written, done)
	if err := p.prepare(false); err != nil {
		return err
	}
	clock := time.NewTicker(100 * time.Millisecond)
	defer clock.Stop()
	p.nextBeat = time.Now().Add(time.Second)
	var commands <-chan Resume
	if async, ok := p.engine.(interface{ SuspendCommands() <-chan Resume }); ok {
		commands = async.SuspendCommands()
	}
	var drain <-chan time.Time
	var writing byte
	broken := false
	// Losing either half of the protocol is fatal to this connection. Wake
	// both peers, but still wait for actual process exit before relaunching.
	disconnect := func(detail string) error {
		if broken {
			return nil
		}
		broken = true
		in = nil
		requests.Close()
		replies.Close()
		return p.observe("disconnect", detail)
	}
	for in != nil || exited != nil || writing != 0 || p.suspended > 0 {
		var send chan frame
		var f frame
		if writing == 0 && !broken && !p.quit && !p.waited {
			if f = p.next(); f.kind != 0 {
				send = out
			}
		}
		select {
		case send <- f:
			writing = f.kind
			p.sent(f.kind)
		case err := <-written:
			if err != nil {
				if err := disconnect("write: " + err.Error()); err != nil {
					return err
				}
			}
			writing = 0
		case resume := <-commands:
			answer, id, view, err := resume(p.delivery)
			if err != nil {
				return err
			}
			p.suspended--
			if err = p.complete(answer, id, view); err != nil {
				return err
			}
		case <-drain:
			// The process is gone. Leave incomplete starts open, never resend.
			commands = nil
			p.suspended = 0
		case err := <-exited:
			drain = time.After(5 * time.Second)
			p.waitErr, p.waited = err, true
			exited = nil
			// Drain the final receipt and close even when Wait wins the race.
			// A descendant inheriting an fd must not keep the supervisor alive.
			requests.SetReadDeadline(time.Now().Add(time.Second))
			replies.SetWriteDeadline(time.Now().Add(time.Second))
		case req := <-in:
			if req.err != nil {
				in = nil
				if !(p.quit && errors.Is(req.err, io.EOF)) {
					if err := disconnect("read: " + req.err.Error()); err != nil {
						return err
					}
				}
				requests.Close()
				continue
			}
			if p.quit {
				continue
			}
			if req.kind == 'A' && p.suspended+len(p.answers)+btoi(writing == 'A') >= 32 {
				// A conforming peer reserves answer credit before capture.
				if err := disconnect("answer credit exceeded"); err != nil {
					return err
				}
				continue
			}
			if err := p.receive(req); err != nil {
				return err
			}
		case now := <-clock.C:
			if !broken && !p.quit && !p.waited {
				if err := p.timer(now, writing != 0 || broken); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func btoi(v bool) int {
	if v {
		return 1
	}
	return 0
}
