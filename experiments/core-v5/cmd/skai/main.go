package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"log"
	"os"
	"time"

	skai "skai/v5"
	"skai/v5/builtin"
)

// Tests replace these to inject journal failures and to count model calls.
var (
	wrapJournal func(skai.File) skai.File
	native      = func(delay time.Duration) []skai.Program {
		return []skai.Program{builtin.Human(), builtin.Think(delay)}
	}
)

func main() {
	log.SetFlags(0)
	log.SetPrefix("skai: ")
	c := skai.Config{Out: os.Stdout, Log: os.Stderr, WrapJournal: wrapJournal}
	flag.StringVar(&c.Project, "project", ".", "project directory")
	flag.StringVar(&c.Journal, "journal", "", "journal file, outside the project")
	flag.StringVar(&c.Programs, "programs", "programs", "directory of programs")
	delay := flag.Duration("think-delay", 0, "how long the think fixture takes")
	flag.IntVar(&c.CrashAt, "crash-at", 0, "test: kill this process at the Nth step")
	flag.BoolVar(&c.LoseUnflushed, "lose-unflushed", false, "test: drop unsynced journal bytes when crash-at fires")
	stats := flag.String("stats", "", "write counters here on an orderly close")
	flag.Parse()
	c.Native = native(*delay)

	s, err := skai.Open(c)
	if err != nil {
		log.Fatal(err)
	}
	in := bufio.NewReader(os.Stdin)
	var readErr error
	for readErr == nil {
		var line []byte
		if line, readErr = in.ReadBytes('\n'); len(line) > 0 {
			s.Receive(line)
		}
	}
	result, err := s.Close()
	if err == nil && *stats != "" {
		var raw []byte
		if raw, err = json.Marshal(result); err == nil {
			err = os.WriteFile(*stats, append(raw, '\n'), 0o644)
		}
	}
	if err != nil {
		log.Fatal(err)
	}
	if !errors.Is(readErr, io.EOF) {
		log.Fatal(readErr)
	}
}
