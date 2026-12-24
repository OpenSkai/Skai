// skai-first serves one bound Studio session over private pipes.
package main

import (
	"bufio"
	"encoding/json"
	"first"
	"first/canvas"
	"flag"
	"log"
	"os"
)

type command struct {
	Op, ID, Target string
	Frame          int
	Mark           json.RawMessage
}

type projection struct {
	Status string          `json:"status"`
	Seq    int             `json:"seq"`
	Marks  []canvas.Stroke `json:"marks"`
}

func (q command) run(s *first.Store) string {
	req := first.Request{ID: q.ID, Actor: "studio", Frame: q.Frame}
	switch q.Op {
	case "load":
		return "ok"
	case "draw":
		if len(q.Mark) == 0 {
			return "invalid"
		}
		req.Core, req.Keys, req.Body = "mark/1", []string{q.ID}, first.New(q.Mark)
	case "undo":
		req.Core, req.Keys, req.Body = "undo/1", []string{q.Target}, first.New(nil)
	default:
		return "invalid"
	}
	r, err := s.Do(req)
	if err != nil {
		log.Print(err)
		return "error"
	}
	return r.Status
}

func main() {
	path := flag.String("journal", "", "private canvas journal")
	flag.Parse()
	s, err := first.Open(*path, canvas.Config())
	if err != nil {
		log.Fatal(err)
	}
	defer s.Close()
	lines := bufio.NewReader(os.Stdin)
	out := json.NewEncoder(os.Stdout)
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			return
		}
		var q command
		status := "invalid"
		if json.Unmarshal(line, &q) == nil {
			status = q.run(s)
		}
		at := s.At()
		if out.Encode(projection{status, at, canvas.Project(s.Snapshot(at))}) != nil {
			return
		}
	}
}
