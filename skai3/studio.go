package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

const maxRestarts = 3

// supervised tells Studio that descriptors 3 and 4 are its pipes. Nobody else is given it.
const supervised = "SKAI_SUPERVISED"

// unsupervised is the environment of this process without that, should it have it itself.
func unsupervised() []string {
	return slices.DeleteFunc(os.Environ(), func(v string) bool { return strings.HasPrefix(v, supervised+"=") })
}

// waits is how long things are waited for. Tests make them shorter.
type waits struct {
	ping, silent, kill time.Duration
}

// drain is how long what an ended Studio had written may still be read. A process it left
// behind could hold its pipe open for ever.
const drain = 200 * time.Millisecond

// Studio is one process of it, from its start to its exit.
type Studio struct {
	n       int // the crossing that started it
	session *Session
	conn    *Conn
	process *os.Process
	reads   *os.File // what it writes
	writes  *os.File // what it reads

	closing bool // it said so
	killing bool // the two seconds have begun
	exited  bool
	pings   int  // the last ping
	waited  bool // that was not answered yet
}

// startStudio records that Studio is about to be started, and starts it.
func (s *Supervisor) startStudio() error {
	f := s.log.handles[s.log.config.studio]
	x := handle(object{"to": s.log.config.actor}, s.log.config.Name)
	s.add(f, x)
	st := &Studio{}
	st.n = s.record(Crossing{F: f.Name, X: x.Name})
	st.session = s.log.sessions[sessionName(st.n)]
	if err := s.commit(); err != nil {
		return err
	}
	argv, _ := names(f.field("studio"))
	s.file.steps.hit()
	cmd, err := st.start(argv)
	if err != nil {
		fmt.Fprintln(os.Stderr, "skai3: Studio could not be run:", err)
		s.end(1)
		return s.cameOut(st.n, handle(object{"unrun": clean(err.Error())}))
	}
	s.file.steps.hit()
	s.studio = st
	st.conn = newConn(st.writes, st, func(err error) {
		s.events <- func() error { return s.disconnected(st, "it could not be written to: "+err.Error()) }
	})
	st.conn.actors[st.session.actor] = true
	s.open = append(s.open, opened{st.conn, st.session})
	if err := s.send(st.conn, object{"session": st.session.name, "actor": st.session.actor, "log": s.log.config.log}); err != nil {
		return err
	}
	received := make(chan struct{})
	go func() {
		st.conn.receive(st.reads, s.arrivals)
		close(received)
	}()
	go func() {
		_ = cmd.Wait() // its state says it all
		_ = st.reads.SetReadDeadline(time.Now().Add(drain))
		time.AfterFunc(drain, func() { st.conn.end() }) // or nothing is taken while answers wait
		s.events <- func() error { st.exited = true; return nil }
		<-received
		s.events <- func() error { return s.exited(st, cmd.ProcessState) }
	}()
	s.ping(st)
	return nil
}

// start makes the process. It reads descriptor 3 and writes 4, and is told so.
func (st *Studio) start(argv []string) (cmd *exec.Cmd, err error) {
	reads, itsOut, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	defer itsOut.Close()
	itsIn, writes, err := os.Pipe()
	if err != nil {
		reads.Close()
		return nil, err
	}
	defer itsIn.Close()
	cmd = exec.Command(argv[0], argv[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr // ours is a connection already
	cmd.Env = append(unsupervised(), supervised+"=1")
	cmd.ExtraFiles = []*os.File{itsIn, itsOut}
	if err := cmd.Start(); err != nil {
		reads.Close()
		writes.Close()
		return nil, err
	}
	st.process, st.reads, st.writes = cmd.Process, reads, writes
	return cmd, nil
}

// after does something later, unless Studio has exited by then.
func (s *Supervisor) after(d time.Duration, st *Studio, do func() error) {
	time.AfterFunc(d, func() {
		s.events <- func() error {
			if st.exited {
				return nil
			}
			return do()
		}
	})
}

// ping asks Studio now and then whether its page is there, and takes note if it does not answer.
func (s *Supervisor) ping(st *Studio) {
	s.after(s.waits.ping, st, func() error {
		if st.session.disconnected {
			return nil
		}
		s.ping(st)
		if st.waited {
			return nil
		}
		st.pings++
		st.waited = true
		asked := st.pings
		s.after(s.waits.silent, st, func() error { return s.unanswered(st, asked) })
		return s.send(st.conn, object{"ping": num(asked)})
	})
}

func (s *Supervisor) unanswered(st *Studio, asked int) error {
	if !st.waited || st.pings != asked || st.session.silent || st.session.disconnected {
		return nil
	}
	if st.conn.handing.Load() {
		// It has said something that we did not take yet, and that may be the answer.
		s.after(10*time.Millisecond, st, func() error { return s.unanswered(st, asked) })
		return nil
	}
	fmt.Fprintf(os.Stderr, "skai3: Studio is silent: ping %d was not answered in %v\n", asked, s.waits.silent)
	return s.observed(st, "silent", fmt.Sprintf("ping %d was not answered in %v", asked, s.waits.silent))
}

// heard is told that something came from Studio.
func (s *Supervisor) heard(st *Studio) error {
	if !st.session.silent {
		return nil
	}
	st.waited = false // or it would never be asked again
	return s.observed(st, "back", "something came from it")
}

// observed records what was seen of a running Studio.
func (s *Supervisor) observed(st *Studio, saw, why string) error {
	f, z := s.log.handles[s.log.at(st.n).F], handle(object{"saw": saw, "why": clean(why)})
	s.add(watch, z)
	s.record(Crossing{F: watch.Name, X: f.Name, Z: z.Name, Session: st.session.name})
	return s.commit()
}

// disconnected ends the connection of a Studio, once.
func (s *Supervisor) disconnected(st *Studio, why string) error {
	if st.session.disconnected {
		return nil
	}
	st.conn.end()
	s.leave(st.conn)
	st.reads.Close()
	st.writes.Close()
	if err := s.observed(st, "disconnected", why); err != nil {
		return err
	}
	s.goes(st)
	return nil
}

// goes gives a Studio that should exit its time to do so.
func (s *Supervisor) goes(st *Studio) {
	if st.killing {
		return
	}
	st.killing = true
	s.after(s.waits.kill, st, func() error { return s.kill(st) })
}

func (s *Supervisor) kill(st *Studio) error {
	x := s.log.at(st.n).F
	s.add(terminate)
	n := s.record(Crossing{F: terminate.Name, X: x, Session: st.session.name})
	if err := s.commit(); err != nil {
		return err
	}
	z := object{"signalled": true}
	if err := st.process.Kill(); err != nil {
		z = object{"error": clean(err.Error())}
	}
	return s.cameOut(n, handle(z))
}

// exited is told how a Studio ended. What comes next depends on whether it said so.
func (s *Supervisor) exited(st *Studio, state *os.ProcessState) error {
	if err := s.disconnected(st, "it exited"); err != nil {
		return err
	}
	z := object{"exit": num(state.ExitCode())}
	if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
		z = object{"signal": unix.SignalName(status.Signal())}
	}
	if err := s.cameOut(st.n, handle(z)); err != nil {
		return err
	}
	switch {
	case st.closing:
		code := 1
		if state.Success() {
			code = 0
		}
		s.end(code)
	case s.restarts == maxRestarts:
		fmt.Fprintf(os.Stderr, "skai3: Studio exited %d times without having said that it closes\n", s.restarts+1)
		s.end(1)
	default:
		s.restarts++
		return s.startStudio()
	}
	return nil
}

// cameOut records what came out of a started crossing.
func (s *Supervisor) cameOut(n int, z *Handle) error {
	s.add(z)
	s.record(Crossing{Of: n, Z: z.Name})
	return s.commit()
}

var errStudioOnly = errors.New("only Studio can say this")
