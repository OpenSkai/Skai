// Command skai is the V7 supervisor. This half lives outside the applications:
// it knows handles, pointers and commits. inside.cjs, the other half, runs in
// each application's process and knows cores.
package main

import (
	"bufio"
	"errors"
	"flag"
	"io"
	"log"
	"os"
)

// Tests replace this to inject journal failures.
var wrapJournal = func(f File) File { return f }

func main() {
	log.SetFlags(0)
	log.SetPrefix("skai: ")
	path := flag.String("journal", "", "journal file")
	apps := flag.String("apps", "apps", "directory of applications")
	steps := &Steps{}
	flag.IntVar(&steps.crashAt, "crash-at", 0, "test: kill this process at the Nth step")
	flag.BoolVar(&steps.loseUnflushed, "lose-unflushed", false, "test: drop unsynced journal bytes when crash-at fires")
	stats := flag.String("stats", "", "write counters here on an orderly close")
	flag.Parse()

	s, err := open(*path, *apps, steps)
	must(err)
	in := bufio.NewReader(os.Stdin)
	for err == nil {
		var line []byte
		if line, err = in.ReadBytes('\n'); len(line) > 0 {
			s.receive(line)
		}
	}
	if !errors.Is(err, io.EOF) {
		log.Fatal(err)
	}
	for _, a := range s.apps {
		a.stop()
	}
	must(s.journal.flush())
	if *stats != "" {
		must(os.WriteFile(*stats, encode(Object{
			"syncs": s.journal.syncs, "flushed_bytes": s.journal.synced, "steps": steps.count,
		}), 0o644))
	}
}

// must stops on the spot. After a failed write nothing in memory is
// trustworthy, and the next start recovers from the journal anyway.
func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}
