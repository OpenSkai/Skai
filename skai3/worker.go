package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"runtime/debug"
	"time"
)

// limits are what an action may use of the worker.
type limits struct {
	time   time.Duration // over all of its steps
	memory int           // bytes
}

var contract = limits{time: 2 * time.Second, memory: 256 << 20}

// sampled is how often the worker's memory is looked at while it runs a step. What it
// takes in between is what it can have over its limit.
const sampled = time.Millisecond

// runner runs one step of an act's action. The last handle is what came out. Those before
// it are new parts of it.
type runner interface {
	run(act int, core *Handle, input Opened) ([]*Handle, error)
}

// Cores runs cores in a worker, one at a time, and stops them at their limits.
type Cores struct {
	limits
	worker *Worker
	spent  map[int]time.Duration // by act
}

func newCores(l limits) *Cores { return &Cores{limits: l, spent: map[int]time.Duration{}} }

// Worker is another process of this program. It has two pipes and nothing else.
type Worker struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

// Tests replace this to have a worker that does not do what it should.
var workerCommand = func() (*exec.Cmd, error) {
	self, err := os.Executable()
	return exec.Command(self, "worker"), err
}

func (c *Cores) start() error {
	cmd, err := workerCommand()
	if err != nil {
		return err
	}
	cmd.Env, cmd.Dir = []string{}, "/"
	w := &Worker{cmd: cmd}
	out, err := cmd.StdoutPipe()
	if err == nil {
		w.in, err = cmd.StdinPipe()
	}
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		return fmt.Errorf("the worker cannot be started: %w", err)
	}
	w.out = bufio.NewReader(out)
	c.worker = w
	if _, err := memoryOf(cmd.Process.Pid); err != nil {
		c.stop()
		return fmt.Errorf("the memory of the worker cannot be watched: %w", err)
	}
	return nil
}

// stop kills the worker and says how it ended.
func (c *Cores) stop() string {
	if c.worker == nil {
		return ""
	}
	_ = c.worker.cmd.Process.Kill()
	_ = c.worker.cmd.Wait()
	ended := c.worker.cmd.ProcessState.String()
	c.worker = nil
	return ended
}

// stopped is what comes out of a step that was stopped. No core can make it.
func stopped(which, why string) *Handle {
	return handle(object{"failed": why, "stopped": which})
}

// stoppedBy reads that again.
func stoppedBy(z *Handle) (which string, ok bool) {
	which = z.str("stopped")
	switch which {
	case "time", "memory", "size", "exit":
		return which, z.Name == stopped(which, z.str("failed")).Name
	}
	return "", false
}

func (c *Cores) run(act int, core *Handle, input Opened) ([]*Handle, error) {
	if c.worker == nil {
		if err := c.start(); err != nil {
			return nil, err
		}
	}
	begin := time.Now()
	made, which, why := c.watch(core, input, c.time-c.spent[act])
	c.spent[act] += time.Since(begin)
	if which != "" {
		ended := c.stop()
		if which == "exit" {
			why += ": " + ended
		}
		made = []*Handle{stopped(which, why)}
	}
	return made, nil
}

// watch has a step run, and says which limit it passed, if it did.
func (c *Cores) watch(core *Handle, input Opened, left time.Duration) (made []*Handle, which, why string) {
	tooLong := fmt.Sprintf("the action used more than %v", c.time)
	if left <= 0 {
		return nil, "time", tooLong
	}
	type said struct {
		line []byte
		err  error
	}
	answer := make(chan said, 1)
	w := c.worker
	go func() {
		_, err := w.in.Write(input.task(core))
		var line []byte
		if err == nil {
			line, err = readLine(w.out, maxLine)
		}
		answer <- said{line, err}
	}()
	timer, look := time.NewTimer(left), time.NewTicker(sampled)
	defer timer.Stop()
	defer look.Stop()
	for {
		select {
		case <-timer.C:
			return nil, "time", tooLong
		case <-look.C:
			if used, err := memoryOf(w.cmd.Process.Pid); err == nil && used > c.memory {
				return nil, "memory", fmt.Sprintf("it used %d MiB, more than %d", used>>20, c.memory>>20)
			}
		case a := <-answer:
			if errors.Is(a.err, errTooLong) {
				return nil, "size", "it returned more than 4 MiB"
			}
			err := a.err
			if err == nil {
				if made, err = readMade(a.line, input.names()); err == nil {
					return made, "", ""
				}
			}
			return nil, "exit", "the worker ended"
		}
	}
}

// readMade reads what a worker says a core made: handles, whose parts are known.
func readMade(line []byte, known map[string]bool) (made []*Handle, err error) {
	v, err := decode(line)
	if err != nil {
		return nil, err
	}
	rows, _ := v.(list)
	for _, row := range rows {
		o, _ := row.(object)
		parts, ok := names(o["parts"])
		if !ok || !has(o, "value", "parts") {
			return nil, errors.New("this is not a handle")
		}
		h, err := newHandle(o["value"], parts...)
		if err != nil {
			return nil, err
		}
		for _, part := range parts {
			if !known[part] {
				return nil, errors.New("this has a part that nobody knows")
			}
		}
		known[h.Name] = true
		made = append(made, h)
	}
	if len(made) == 0 {
		return nil, errors.New("this is nothing")
	}
	return made, nil
}

// work is what the worker does: it reads a step, runs its core, and says what that made.
func work(in io.Reader, out io.Writer) error {
	parent := os.Getppid()
	go func() { // nobody would stop a core any more
		for os.Getppid() == parent {
			time.Sleep(100 * time.Millisecond)
		}
		os.Exit(1)
	}()
	debug.SetMemoryLimit(int64(contract.memory) * 3 / 4) // so that garbage is not what is too much
	programs := Programs{}
	tasks := bufio.NewReader(in)
	for {
		line, err := tasks.ReadBytes('\n')
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		v, err := decode(line)
		if err != nil {
			return err
		}
		task := v.(object)
		core := task["core"].(object)["value"].(object)
		said := list{}
		for _, h := range programs.run(core["core"].(string), core["source"].(string), task["input"].(object)) {
			said = append(said, h.text)
		}
		text, err := encode(said)
		if err != nil {
			return err
		}
		if _, err := out.Write(append(text, '\n')); err != nil {
			return err
		}
		v, task, core, said, text = nil, nil, nil, nil, nil
		var m runtime.MemStats
		if runtime.ReadMemStats(&m); int(m.HeapSys-m.HeapReleased) > contract.memory/4 {
			// What one action used is not to count for the next, compiled cores included.
			programs = Programs{}
			debug.FreeOSMemory()
		}
	}
}
