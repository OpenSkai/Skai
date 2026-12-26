// Command skai3 is the Skai supervisor: it gives handles to functions, and keeps a log of
// what came out. SPEC.md is what it does. It knows nothing of what a core is for.
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	code, err := run(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "skai3:", err)
		code = 1
	}
	os.Exit(code)
}

const usage = "skai3 -log FILE [-cores DIR] [-grants FILE] [-actor NAME] [-studio PROGRAM [ARGUMENTS...]]" +
	" | skai3 verify LOG | skai3 index LOG"

func run(args []string) (code int, err error) {
	if len(args) == 1 && args[0] == "worker" {
		return 0, work(os.Stdin, os.Stdout)
	}
	if len(args) == 2 && args[0] == "verify" {
		out := bufio.NewWriter(os.Stdout)
		cores := newCores(contract)
		defer cores.stop()
		code, err := verify(args[1], cores, out)
		return code, errors.Join(err, out.Flush())
	}
	if len(args) == 2 && args[0] == "index" {
		out := bufio.NewWriter(os.Stdout)
		return 0, errors.Join(index(args[1], out), out.Flush())
	}
	return supervise(args)
}

// options are the command line.
type options struct {
	log    string
	read   settings
	steps  Steps
	waits  waits
	limits limits
}

// readOptions reads the command line and the files it names.
func readOptions(args []string) (*options, error) {
	o := &options{}
	flags := flag.NewFlagSet("skai3", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&o.log, "log", "", "the log")
	coreDir := flags.String("cores", "", "a folder of more cores")
	grantFile := flags.String("grants", "", "who may have which command run, and whose places they may change")
	flags.StringVar(&o.read.actor, "actor", "human", "who Studio is for")
	var studio []string
	flags.Func("studio", "the program that is Studio, and all of its arguments", func(program string) error {
		studio = append([]string{program}, flags.Args()...)
		return errors.New("what is left is for Studio")
	})
	flags.IntVar(&o.steps.crashAt, "crash-at", 0, "test: kill this process at its Nth step")
	flags.BoolVar(&o.steps.loseUnsynced, "lose-unsynced", false, "test: and first cut the log to what was synced")
	flags.DurationVar(&o.waits.ping, "test-ping", 5*time.Second, "test: between pings")
	flags.DurationVar(&o.waits.silent, "test-silent", 5*time.Second, "test: to answer a ping")
	flags.DurationVar(&o.waits.kill, "test-kill", 2*time.Second, "test: to exit")
	flags.DurationVar(&o.limits.time, "test-time", contract.time, "test: that an action may use")
	flags.IntVar(&o.limits.memory, "test-memory", contract.memory, "test: bytes that an action may use")
	if err := flags.Parse(args); err != nil && studio == nil {
		return nil, fmt.Errorf("%w\n%s", err, usage)
	}
	if o.log == "" || studio == nil && flags.NArg() > 0 {
		return nil, errors.New(usage)
	}
	if !isActor(o.read.actor) {
		return nil, errors.New("-actor is a text of 1 to 100 characters")
	}
	var err error
	if studio != nil {
		if o.read.studio, err = studioHandle(studio); err != nil {
			return nil, err
		}
	}
	if o.read.cores, err = readCores(*coreDir); err != nil {
		return nil, err
	}
	return o, o.read.readGrants(*grantFile)
}

func supervise(args []string) (code int, err error) {
	o, err := readOptions(args)
	if err != nil {
		return 1, err
	}
	l, file, err := openLog(o.log, &o.steps)
	if err != nil {
		return 1, err
	}
	s := &Supervisor{log: l, file: file, cores: newCores(o.limits), waits: o.waits, arrivals: make(chan arrival), events: make(chan func() error),
		running: map[int]bool{}, waiting: map[string]int{}}
	defer s.cores.stop()
	if err := s.boot(o.read); err != nil {
		return 1, err
	}
	if err := s.cores.start(); err != nil { // so that nobody waits for it later
		return 1, err
	}

	// Whoever drives us may go away. Then a write fails, and does not end us and Studio with it.
	signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)
	s.host = newConn(os.Stdout, nil, func(err error) {
		s.events <- func() error {
			s.leave(s.host)
			if o.read.studio == nil {
				return err
			}
			fmt.Fprintln(os.Stderr, "skai3:", err)
			return nil
		}
	})
	go s.host.receive(os.Stdin, s.arrivals)
	if o.read.studio != nil {
		if err := s.startStudio(); err != nil {
			return 1, err
		}
	}
	if err := s.serve(); err != nil {
		return 1, err
	}
	if o.read.studio != nil { // nobody has to be there to read the rest
		time.AfterFunc(o.waits.kill, func() { s.host.end() })
	}
	s.host.drained(1)
	return s.code, nil
}
