package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"strconv"
)

//go:embed counter.sh
var counter string

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: one LOG STEPS")
	}
	steps, err := strconv.Atoi(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	s, err := Open(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	if len(s.Cores) == 0 {
		s.Boot(counter)
	}
	c := s.Cores[0]
	fmt.Println("core", c.UUID[:8])
	show := func() {
		h := c.NextRelation
		content := fmt.Sprint(s.Handles[h.PointsTo].Source.Content)
		if h.PointsTo == h.Drives {
			content = "(its own code)"
		}
		fmt.Printf("  drives %s  points-to %s  %s\n", h.Drives[:10], h.PointsTo[:10], content)
	}
	show()
	for range steps {
		if err := s.Step(c); err != nil {
			log.Fatal(err)
		}
		show()
	}
}
