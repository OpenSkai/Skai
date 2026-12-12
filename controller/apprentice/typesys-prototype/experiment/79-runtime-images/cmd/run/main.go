// Command run boots one embedded controller or checks a recorded conversation.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"skyra/typesys-prototype/drive"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	kind := flag.String("image", "think", "think or act")
	replay := flag.String("replay", "", "offline Studio journal or experiment 79 trace")
	record := flag.String("record", "", "save each completed turn to a new private trace")
	flag.Parse()
	var image images.Image
	switch *kind {
	case "think":
		image = images.Think()
	case "act":
		image = images.Act()
	default:
		return errors.New("unknown image")
	}
	if *replay != "" {
		if flag.NArg() != 0 || *record != "" {
			return errors.New("replay takes only -image and -replay")
		}
		var trace images.Trace
		if err := load(*replay, &trace); err != nil {
			return err
		}
		runtime, err := trace.Replay(image)
		if err != nil {
			return err
		}
		calls, asks, statuses := 0, 0, 0
		for _, t := range trace.Turns {
			calls += len(t.Calls)
			asks += len(t.Exchanges)
			statuses += len(t.Status)
		}
		fmt.Printf("Verified %d turns, %d model inputs, %d calls, %d notifications. Image %s\n", len(trace.Turns), asks, calls, statuses, runtime.ImageSHA256())
		return nil
	}
	if (*kind == "think" && flag.NArg() != 1) || (*kind == "act" && flag.NArg() != 2) {
		return errors.New("usage: run -image think NODE.json | run -image act NODE.json PROGRAM.star")
	}
	var n node.Node
	if err := load(flag.Arg(0), &n); err != nil {
		return err
	}
	r, err := images.Boot(n, image)
	if err != nil {
		return err
	}
	shell, err := readonly.Open(n)
	if err != nil {
		return err
	}
	defer shell.Close()
	var trace *images.Trace
	if *record != "" {
		if _, err := os.Lstat(*record); err == nil {
			return fmt.Errorf("trace already exists: %s", *record)
		} else if !os.IsNotExist(err) {
			return err
		}
		trace = r.NewTrace()
	}
	var provider *drive.ClaudeSession
	defer func() {
		if provider != nil {
			os.RemoveAll(provider.Dir)
		}
	}()
	ask := func(system, delta string) (string, error) {
		if provider == nil {
			root, err := os.MkdirTemp("", "skyra-79-")
			if err != nil {
				return "", err
			}
			provider = &drive.ClaudeSession{Model: drive.NewClaudeModel(), Dir: root}
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return provider.Ask(ctx, system, delta)
	}
	input := n.Goal
	if flag.NArg() == 2 {
		data, err := os.ReadFile(flag.Arg(1))
		if err != nil {
			return err
		}
		input = string(data)
	}
	scanner := bufio.NewScanner(os.Stdin)
	for {
		notices, finish := drive.TerminalNotifications(os.Stderr)
		d := images.Driver{Ask: ask, Exec: shell.Exec, Notify: notices.Emit}
		var result images.Result
		if trace != nil {
			result, err = trace.Record(r, input, d)
		} else {
			result, err = r.Run(input, d)
		}
		notices.Dropped = result.Dropped
		finish()
		if err != nil {
			return err
		}
		if trace != nil {
			if err := save(*record, trace); err != nil {
				return err
			}
		}
		if result.Message == "" {
			if err = json.NewEncoder(os.Stdout).Encode(struct {
				Frame  any
				Result images.Result
			}{r.Snapshot(), result}); err != nil {
				return err
			}
			if result.End != nil && result.End.Refusal != nil {
				return result.End.Refusal
			}
			return nil
		}
		fmt.Println(result.Message)
		fmt.Fprint(os.Stderr, "> ")
		for {
			if !scanner.Scan() {
				return scanner.Err()
			}
			input = scanner.Text()
			if strings.TrimSpace(input) != "" {
				break
			}
		}
	}
}

func load(path string, v any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// Publish a complete file only. A first write must never replace an existing trace.
func save(path string, t *images.Trace) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".skyra79-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(t)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if len(t.Turns) == 1 {
		return os.Link(f.Name(), path)
	}
	return os.Rename(f.Name(), path)
}
