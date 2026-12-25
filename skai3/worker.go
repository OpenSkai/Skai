package main

import (
	"io"
	"os"
	"os/exec"
	"sync"
	"time"
)

const (
	workerFrameLimit = 8 << 20
	workerRSSLimit   = 256 << 20
	workerDepth      = 96
)

var workerStops = map[string]bool{
	"too many steps": true, "worker memory": true, "worker timeout": true,
	"worker input limit": true, "worker output limit": true, "worker output too deep": true,
	"worker died": true, "worker monitor failed": true,
}

type WorkerStats struct {
	Queue, Execution, Replacement, Termination time.Duration
	PeakRSS                                    uint64
	Stop                                       string
}

// Worker owns one serial stream. A failed exchange discards the entire
// stream, including buffered bytes, before another invocation can start.
type Worker struct {
	Before func(operation string, pid int) error
	After  func(operation string, pid int, failure string) error
	Exited func(pid, code int) error
	Reason string

	mu          sync.Mutex
	cmd         *exec.Cmd
	in          io.WriteCloser
	out         io.ReadCloser
	replacement time.Duration
	exited      chan error
}

func (w *Worker) Start() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.start()
}

func (w *Worker) start() error {
	if w.cmd != nil {
		return nil
	}
	start := time.Now()
	defer func() { w.replacement = time.Since(start) }()
	w.Reason = ""
	path, err := os.Executable()
	if err != nil {
		return err
	}
	cmd := exec.Command(path, "--skai-core-worker")
	cmd.Env = append(os.Environ(), "GORACE="+os.Getenv("GORACE")+" atexit_sleep_ms=0")
	in, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		in.Close()
		return err
	}
	if w.Before != nil {
		if err = w.Before("launch", 0); err != nil {
			in.Close()
			out.Close()
			return err
		}
	}
	pid, failure := 0, ""
	err = cmd.Start()
	if err != nil {
		failure = err.Error()
	} else {
		w.cmd, w.in, w.out = cmd, in, out
		pid = cmd.Process.Pid
		exited := make(chan error, 1)
		w.exited = exited
		go func() { exited <- cmd.Wait() }()
	}
	if w.After != nil {
		if recordErr := w.After("launch", pid, failure); recordErr != nil {
			if w.cmd != nil {
				w.abandon()
			}
			return recordErr
		}
	}
	return err
}

// On a persistence error no further signals may be sent.
func (w *Worker) abandon() {
	w.cmd = nil
	w.in.Close()
	w.out.Close()
}

func (w *Worker) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.cmd == nil {
		return nil
	}
	w.Reason = ""
	w.in.Close()
	select {
	case err := <-w.exited:
		return w.recordExit(err)
	case <-time.After(time.Second):
		w.Reason = "shutdown"
		return w.kill()
	}
}

func (w *Worker) recordExit(err error) error {
	cmd := w.cmd
	w.cmd = nil
	if cmd.ProcessState == nil {
		return err
	}
	if w.Exited != nil {
		return w.Exited(cmd.Process.Pid, cmd.ProcessState.ExitCode())
	}
	return nil
}

func (w *Worker) kill() error {
	pid := w.cmd.Process.Pid
	if w.Before != nil {
		if err := w.Before("kill", pid); err != nil {
			w.abandon()
			return err
		}
	}
	failure := ""
	if err := w.cmd.Process.Kill(); err != nil {
		failure = err.Error()
	}
	if w.After != nil {
		if err := w.After("kill", pid, failure); err != nil {
			w.abandon()
			return err
		}
	}
	return w.recordExit(<-w.exited)
}

func (w *Worker) Call(core *Handle, input Opened, budget time.Duration) (made []*Handle, stats WorkerStats, err error) {
	queued := time.Now()
	w.mu.Lock()
	defer w.mu.Unlock()
	stats.Queue = time.Since(queued)
	if err = w.start(); err != nil {
		return
	}
	stats.Replacement, w.replacement = w.replacement, 0
	start := time.Now()
	made, stats.Stop = w.exchange(core, input, start.Add(budget), &stats)
	stats.Execution = time.Since(start)
	if stats.Stop != "" {
		w.Reason = stats.Stop
		start = time.Now()
		err = w.kill()
		stats.Termination = time.Since(start)
		made = []*Handle{failed(stats.Stop)}
	}
	return
}

func (w *Worker) exchange(core *Handle, input Opened, deadline time.Time, stats *WorkerStats) ([]*Handle, string) {
	request, err := workerFrame('C', append([]*Handle{core, input.x}, input.parts...))
	if err != nil {
		return nil, "worker input limit"
	}
	if time.Until(deadline) <= 0 {
		return nil, "worker timeout"
	}
	type result struct {
		made []*Handle
		stop string
	}
	done := make(chan result, 1)
	in, out := w.in, w.out
	go func() {
		if _, err := in.Write(request); err != nil {
			done <- result{nil, "worker died"}
			return
		}
		made, stop := workerReply(out)
		done <- result{made, stop}
	}()
	timer := time.NewTimer(time.Until(deadline))
	defer timer.Stop()
	ticker := time.NewTicker(5 * time.Millisecond)
	defer ticker.Stop()
	for {
		var reply result
		select {
		case <-timer.C:
			return nil, "worker timeout"
		case <-ticker.C:
		case reply = <-done:
			if reply.stop == "worker died" {
				return nil, reply.stop
			}
		}
		if time.Until(deadline) <= 0 {
			return nil, "worker timeout"
		}
		rss, err := workerRSS(w.cmd.Process.Pid)
		if err != nil {
			return nil, "worker monitor failed"
		}
		stats.PeakRSS = max(stats.PeakRSS, rss)
		if rss > workerRSSLimit {
			return nil, "worker memory"
		}
		if reply.made != nil || reply.stop != "" {
			return reply.made, reply.stop
		}
	}
}
