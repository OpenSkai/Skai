package main

import (
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"
)

type Studio struct {
	n              int
	f              string
	sess           *Sess
	conn           *Conn
	cmd            *exec.Cmd
	gone, exited   bool
	wanted, killed bool
	silent         bool
	ping, answered int
	pinged, heard  time.Time
}

func (s *Sup) startStudio() {
	s.starts++
	e := s.begin(0)
	f := s.cfg.studio
	n := s.cross(e, X{F: f, X: s.add(e, mk(M{"to": s.cfg.actor}, s.config))})
	s.commit(e, true)
	r1, w1, _ := os.Pipe()
	r2, w2, _ := os.Pipe()
	st := &Studio{n: n, f: f, cmd: exec.Command(s.studio[0], s.studio[1:]...)}
	st.cmd.ExtraFiles = []*os.File{r1, w2}
	st.cmd.Stderr = os.Stderr
	if FAULT != "no-supervised" && (FAULT != "supervised-once" || s.starts == 1) {
		st.cmd.Env = append(os.Environ(), "SKAI_SUPERVISED=1")
	}
	if FAULT == "supervised-alone" {
		st.cmd.Env = []string{"SKAI_SUPERVISED=1"}
	}
	if FAULT == "supervised-all" {
		os.Setenv("SKAI_SUPERVISED", "1")
	}
	s.step()
	err := st.cmd.Start()
	s.step()
	r1.Close()
	w2.Close()
	if err != nil {
		e = s.begin(0)
		z := M{"unrun": err.Error()}
		if FAULT == "unrun-is-exit" {
			z = M{"exit": 127}
		}
		s.cross(e, X{Of: n, Z: s.add(e, mk(z))})
		s.commit(e, true)
		fmt.Fprintln(os.Stderr, "skai3: Studio cannot be run:", err)
		s.code, s.ending = 1, true
		return
	}
	s.running++
	st.sess = s.sessions[fmt.Sprint("s", n)]
	st.conn = s.connect(w1)
	st.conn.studio = st
	st.sess.conn = st.conn
	st.conn.actors[s.cfg.actor], st.conn.sess[st.sess.name] = true, st.sess
	st.conn.push(M{"session": st.sess.name, "actor": s.cfg.actor, "log": s.identity})
	go s.listen(st.conn, r2, func() { s.lost(st, "its pipe ended") })
	go func() { st.cmd.Wait(); s.job(func() { s.left(st) }) }()
	go func() {
		for i := 1; ; i++ {
			time.Sleep(700 * time.Millisecond)
			stop := false
			done := make(chan bool)
			s.job(func() { stop = st.gone || st.exited || st.wanted; close(done) })
			<-done
			if stop {
				return
			}
			if st.answered == st.ping {
				st.pinged = time.Now()
				st.ping = i
				st.conn.push(M{"ping": i})
			} else if time.Since(st.pinged) > 5*time.Second && !st.silent {
				s.job(func() { s.quiet(st) })
			}
		}
	}()
}
func (s *Sup) saw(st *Studio, what, why string) {
	e := s.begin(0)
	s.cross(e, X{F: s.add(e, op("watch")), X: st.f, Z: s.add(e, mk(M{"saw": what, "why": why})), Session: st.sess.name})
	s.commit(e, true)
}
func (s *Sup) quiet(st *Studio) {
	if st.silent || st.gone || st.exited {
		return
	}
	st.silent = true
	fmt.Fprintln(os.Stderr, "skai3: Studio is silent")
	s.saw(st, "silent", "no answer to a ping within five seconds")
	if FAULT == "silent-is-death" {
		s.terminate(st)
	}
}
func (s *Sup) back(st *Studio) {
	if st.silent && !st.gone && !st.exited {
		st.silent = false
		if FAULT != "never-back" {
			s.saw(st, "back", "it said something")
		}
	}
}
func (s *Sup) lost(st *Studio, why string) {
	if st.gone {
		return
	}
	st.gone = true
	if FAULT != "no-disconnected" {
		s.saw(st, "disconnected", why)
	}
	st.conn.end()
	st.conn.mu.Lock()
	st.conn.dead = true
	st.conn.cond.Broadcast()
	st.conn.mu.Unlock()
	s.later(st)
}
func (s *Sup) wanted(st *Studio) { st.wanted = true; s.later(st) }
func (s *Sup) later(st *Studio) {
	time.AfterFunc(2*time.Second, func() {
		s.job(func() {
			if !st.exited && FAULT != "never-kills" {
				s.terminate(st)
			}
		})
	})
}
func (s *Sup) terminate(st *Studio) {
	if st.killed {
		return
	}
	st.killed = true
	e := s.begin(0)
	n := s.cross(e, X{F: s.add(e, op("terminate")), X: st.f, Session: st.sess.name})
	s.commit(e, true)
	s.step()
	z := M{"signalled": true}
	kill := syscall.SIGKILL
	if FAULT == "signal-is-exit" {
		kill = syscall.SIGTERM
	}
	if err := st.cmd.Process.Signal(kill); err != nil {
		z = M{"error": err.Error()}
	}
	s.step()
	e = s.begin(0)
	s.cross(e, X{Of: n, Z: s.add(e, mk(z))})
	s.commit(e, true)
	if FAULT == "signal-is-exit" {
		s.left(st)
	}
}
func (s *Sup) left(st *Studio) {
	if st.exited {
		return
	}
	s.lost(st, "it exited")
	st.exited = true
	s.running--
	z, ok := M{"signal": "killed"}, false
	if ps := st.cmd.ProcessState; ps != nil {
		if ws := ps.Sys().(syscall.WaitStatus); ws.Signaled() {
			z = M{"signal": ws.Signal().String()}
		} else {
			z, ok = M{"exit": ws.ExitStatus()}, ws.ExitStatus() == 0
		}
	}
	e := s.begin(0)
	s.cross(e, X{Of: st.n, Z: s.add(e, mk(z))})
	s.commit(e, true)
	if st.wanted {
		s.ending = true
		if !ok {
			s.code = 1
		}
		return
	}
	max := 4
	if FAULT == "starts-more" {
		max = 5
	}
	if s.starts < max {
		s.startStudio()
		return
	}
	fmt.Fprintln(os.Stderr, "skai3: Studio ended four times")
	s.code, s.ending = 1, true
}
