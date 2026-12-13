package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	policy "skyra/typesys-prototype/experiment/81-image-context"
	"skyra/typesys-prototype/experiment/node"
)

// Import an explicitly selected, pre-journal Studio transcript. Those releases
// recorded argv but not origins or status timestamps. No live tools are used.
func importLegacy(base, path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	h := history{Version: 1}
	var t turnRecord
	var cwd string
	dec := json.NewDecoder(f)
	for {
		var row struct {
			Type, SessionId string
			Shape           struct{ System []struct{ Text string } }
			Message         struct{ Content json.RawMessage }
		}
		if err = dec.Decode(&row); err == io.EOF {
			break
		} else if err != nil {
			return err
		}
		switch row.Type {
		case "api-request-shape":
			for _, part := range row.Shape.System {
				if !strings.HasPrefix(part.Text, "You are Think,") {
					continue
				}
				i := strings.LastIndex(part.Text, "\nreceived = ")
				if i < 0 {
					continue
				}
				if err = json.Unmarshal([]byte(part.Text[i+len("\nreceived = "):]), &h.Node); err != nil {
					return err
				}
				cwd = h.Node.Directory
			}
		case "user":
			var delta string
			if row.SessionId != id || json.Unmarshal(row.Message.Content, &delta) != nil {
				return errors.New("unexpected legacy user message")
			}
			var input struct{ Held map[int]json.RawMessage }
			line, _, ok := strings.Cut(delta, "\nActive state:")
			if !ok || json.Unmarshal([]byte(line), &input) != nil {
				return errors.New("unknown legacy frame")
			}
			var keys []int
			for k := range input.Held {
				keys = append(keys, k)
			}
			sort.Ints(keys)
			for _, k := range keys {
				value := input.Held[k]
				var text string
				if json.Unmarshal(value, &text) == nil {
					if t.User != "" {
						return errors.New("incomplete prior turn")
					}
					t.User = text
					continue
				}
				var a struct {
					Argv           []string
					Exit           int
					Stdout, Stderr string
				}
				if json.Unmarshal(value, &a) != nil || len(a.Argv) == 0 {
					return errors.New("invalid observation at $" + strconv.Itoa(k))
				}
				o := node.Observation{Exit: a.Exit, Stdout: a.Stdout, Stderr: a.Stderr, Origin: cwd}
				if a.Argv[0] == "ls" && len(a.Argv) == 2 && a.Exit == 0 {
					o.Origin = a.Argv[1]
					if !filepath.IsAbs(o.Origin) {
						o.Origin = filepath.Join(cwd, o.Origin)
					}
				}
				t.Calls = append(t.Calls, call{node.Exec{Directory: cwd, Argv: a.Argv}, o})
				if a.Argv[0] == "cd" && a.Exit == 0 {
					cwd = a.Stdout
				}
			}
		case "assistant":
			var blocks []struct{ Type, Text string }
			if err = json.Unmarshal(row.Message.Content, &blocks); err != nil {
				return err
			}
			for _, block := range blocks {
				if block.Type != "text" {
					continue
				}
				if t.User == "" || row.SessionId != id {
					return errors.New("unpaired reply")
				}
				t.Exchanges = append(t.Exchanges, exchange{Response: block.Text})
				var reply struct{ Message string }
				if json.Unmarshal([]byte(block.Text), &reply) == nil && reply.Message != "" {
					t.Reply = reply.Message
					h.Turns = append(h.Turns, t)
					t = turnRecord{}
				}
			}
		}
	}
	if len(h.Turns) == 0 || h.Node.Goal != h.Turns[0].User || !filepath.IsAbs(h.Node.Directory) {
		return errors.New("missing Studio node")
	}
	core, err := images.Boot(h.Node, policy.Think())
	if err != nil {
		return err
	}
	if err = h.replay(core, true); err != nil {
		return err
	}
	s, err := openStore(base, id)
	if err != nil {
		return err
	}
	defer s.lock.Close()
	if len(s.Turns) != 0 {
		return errors.New("already imported")
	}
	s.history = h
	if err = s.save(); err != nil {
		return err
	}
	fmt.Printf("Imported %d completed turns from %s\n", len(h.Turns), filepath.Base(path))
	return nil
}
