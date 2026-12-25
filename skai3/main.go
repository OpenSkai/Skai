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
)

func main() {
	if diagnosticPath != "" || (len(os.Args) > 1 && os.Args[1] == "studio") {
		os.Exit(studioMain(os.Args[1:]))
	}
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "skai3:", err)
		os.Exit(1)
	}
}

const usage = "skai3 -log FILE [-cores DIR] [-grants FILE] | skai3 verify LOG | skai3 index LOG"

func run(args []string) error {
	if len(args) == 2 && args[0] == "verify" {
		out := bufio.NewWriter(os.Stdout)
		good, err := verify(args[1], &Programs{}, out)
		if err := errors.Join(err, out.Flush()); err != nil {
			return err
		}
		if !good {
			os.Exit(1)
		}
		return nil
	}
	if len(args) == 2 && args[0] == "index" {
		out := bufio.NewWriter(os.Stdout)
		return errors.Join(index(args[1], out), out.Flush())
	}

	flags := flag.NewFlagSet("skai3", flag.ExitOnError)
	path := flags.String("log", "", "the log")
	coreDir := flags.String("cores", "", "a folder of more cores")
	grantFile := flags.String("grants", "", "who may have which command run")
	steps := &Steps{}
	flags.IntVar(&steps.crashAt, "crash-at", 0, "test: kill this process at its Nth step")
	flags.BoolVar(&steps.loseUnsynced, "lose-unsynced", false, "test: and first cut the log to what was synced")
	_ = flags.Parse(args) // it exits on an error
	if *path == "" || flags.NArg() > 0 {
		return errors.New(usage)
	}

	cores, err := readCores(*coreDir)
	if err != nil {
		return err
	}
	grants, err := readGrants(*grantFile)
	if err != nil {
		return err
	}
	l, file, err := openLog(*path, steps)
	if err != nil {
		return err
	}
	s := &Supervisor{log: l, file: file, cores: cores, grants: grants, finished: make(chan finished), out: os.Stdout}

	defer s.meter.worker.Close()
	requests := make(chan []byte)
	var readErr error
	go func() {
		defer close(requests)
		in := bufio.NewReader(os.Stdin)
		for readErr == nil {
			var line []byte
			if line, readErr = in.ReadBytes('\n'); len(line) > 0 {
				requests <- line
			}
		}
	}()
	if err := s.serve(requests); err != nil {
		return err
	}
	if !errors.Is(readErr, io.EOF) {
		return readErr
	}
	return nil
}
