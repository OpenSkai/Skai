// Studio uses one private stdio connection per node. No web server or shared state.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"time"

	"skyra/typesys-prototype/act"
	"skyra/typesys-prototype/drive"
	boot "skyra/typesys-prototype/experiment/77-act-bootloader"
	think "skyra/typesys-prototype/experiment/78-think"
	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly"
)

type request struct {
	Session string
	Resume  bool
	Mode    string
	Node    node.Node
	Text    string
}

type statusEvent struct {
	Type string `json:"type"`
	act.Status
	TS string `json:"ts"`
}

type event struct {
	Cwd     string   `json:"cwd,omitempty"`
	Origin  string   `json:"origin,omitempty"`
	Argv    []string `json:"argv,omitempty"`
	Dropped int      `json:"dropped,omitempty"`
	Kind    string   `json:"kind"`
	Text    string   `json:"text"`
	Exit    int      `json:"exit"`
	Output  string   `json:"output,omitempty"`
}

func serve(ctx context.Context, in io.Reader, out io.Writer, ask think.Ask) error {
	return serveRuntime(ctx, in, out, ask, "", nil)
}

func execEvent(e node.Exec, result node.Observation) event {
	return event{Kind: "exec", Cwd: e.Directory, Origin: result.Origin, Argv: e.Argv, Text: strings.Join(e.Argv, " "), Exit: result.Exit, Output: result.Stdout + result.Stderr}
}

func serveRuntime(ctx context.Context, in io.Reader, out io.Writer, ask think.Ask, base string, provider *drive.ClaudeSession) error {
	decoder := json.NewDecoder(in)
	// A single writer keeps status, exec and reply events in order. A normal
	// event waits for delivery, leaving room for a whole turn of async pings.
	enc := json.NewEncoder(out)
	queue := make(chan any, act.MaxNotifications+1)
	ack := make(chan error, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		var err error
		for v := range queue {
			if err == nil {
				err = enc.Encode(v)
			}
			if _, ok := v.(event); ok {
				ack <- err
			}
		}
	}()
	defer func() { close(queue); <-done }()
	write := func(e event) error { queue <- e; return <-ack }
	var recording *turnRecord
	notices := &act.Notifications{Emit: func(s act.Status) {
		ping := statusEvent{"status", s, time.Now().UTC().Format(time.RFC3339Nano)}
		if recording != nil {
			recording.Status = append(recording.Status, ping)
		}
		queue <- ping
	}}
	var r request
	if err := decoder.Decode(&r); err != nil {
		return err
	}
	var log *store
	if r.Mode == "think" && r.Session != "" {
		var err error
		log, err = openStore(base, r.Session)
		if err != nil {
			return err
		}
		defer log.lock.Close()
		if r.Resume {
			if len(log.Turns) == 0 || log.Node.Directory != r.Node.Directory || !reflect.DeepEqual(log.Node.Executables, r.Node.Executables) {
				return errors.New("saved workspace or grants do not match")
			}
			r.Node = log.Node
		} else if len(log.Turns) > 0 {
			return errors.New("conversation exists, reopen it from History")
		}
		if provider != nil {
			provider.Dir = filepath.Join(log.dir, "provider")
		}
	}
	if r.Resume && log == nil {
		return errors.New("no saved conversation")
	}
	if strings.TrimSpace(r.Node.Goal) == "" {
		return errors.New("missing goal")
	}
	var shell *readonly.Shell
	defer func() {
		if shell != nil {
			shell.Close()
		}
	}()
	open := func() error {
		if shell != nil {
			return nil
		}
		var err error
		shell, err = readonly.Open(r.Node)
		return err
	}
	observe := func(e node.Exec) node.Observation {
		result := shell.Exec(e)
		if result.Origin == "" {
			result.Origin = e.Directory
		}
		if recording != nil {
			recording.Calls = append(recording.Calls, call{e, result})
		}
		write(execEvent(e, result))
		return result
	}
	switch r.Mode {
	case "act":
		if err := open(); err != nil {
			return err
		}
		result := boot.Boot(r.Node).RunWithStatus(r.Text, observe, notices)
		end := result.End
		if end.Refusal != nil {
			return fmt.Errorf("line %d · %w", end.Line, end.Refusal)
		}
		return write(event{Dropped: notices.Dropped, Kind: "end", Text: end.Kind, Output: end.Final})
	case "think":
		core, err := think.Boot(r.Node)
		if err != nil {
			return err
		}
		prefix := ""
		if log != nil {
			if r.Resume {
				if err = log.replay(core, false); err != nil {
					return err
				}
				if log.System == core.System() && log.ProviderID != "" {
					if provider != nil {
						provider.Resume(log.ProviderID, core.System())
					}
				} else {
					prefix = log.context()
				}
				for _, t := range log.Turns {
					if err = write(event{Kind: "user", Text: t.User}); err != nil {
						return err
					}
					for _, c := range t.Calls {
						if err = write(execEvent(c.Request, c.Result)); err != nil {
							return err
						}
					}
					for _, ping := range t.Status {
						queue <- ping
					}
					if err = write(event{Kind: "reply", Text: t.Reply, Dropped: t.Dropped}); err != nil {
						return err
					}
				}
				if err = write(event{Kind: "ready"}); err != nil {
					return err
				}
			}
			log.Version = 1
			log.Node = r.Node
			log.System = core.System()
		}
		for {
			if r.Resume {
				var follow struct{ Text string }
				if err = decoder.Decode(&follow); err != nil {
					return err
				}
				r.Text = follow.Text
			}
			r.Resume = true
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err = open(); err != nil {
				return err
			}
			if log != nil {
				recording = &turnRecord{User: r.Text}
				// If interrupted, never resume a provider that may have seen uncommitted work.
				if log.ProviderID != "" {
					log.ProviderID = ""
					if err = log.save(); err != nil {
						return err
					}
				}
			}
			liveAsk := func(system, delta string) (string, error) {
				raw, err := ask(system, prefix+delta)
				prefix = ""
				if recording != nil {
					recording.Exchanges = append(recording.Exchanges, exchange{delta, raw})
				}
				return raw, err
			}
			reply, err := core.TurnWithStatus(r.Text, liveAsk, observe, notices)
			if err != nil {
				return err
			}
			if log != nil {
				recording.Reply = reply
				recording.Dropped = notices.Dropped
				log.Turns = append(log.Turns, *recording)
				if provider != nil {
					log.ProviderID = provider.ID()
				}
				if err = log.save(); err != nil {
					return err
				}
			}
			if err = write(event{Dropped: notices.Dropped, Kind: "reply", Text: reply}); err != nil {
				return err
			}
		}
	default:
		return errors.New("unknown mode")
	}
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()
	config, err := os.UserConfigDir()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	base := filepath.Join(config, "Skyra Studio", "Think")
	if len(os.Args) == 3 && os.Args[1] == "--import-legacy" {
		if err := importLegacy(base, os.Args[2]); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	session := &drive.ClaudeSession{Model: drive.NewClaudeModel()}
	var temp string
	defer func() {
		if temp != "" {
			os.RemoveAll(temp)
		}
	}()
	ask := func(system, delta string) (string, error) {
		if session.Dir == "" {
			dir, err := os.MkdirTemp("", "studio-")
			if err != nil {
				return "", err
			}
			temp = dir
			session.Dir = dir
		}
		turn, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		return session.Ask(turn, system, delta)
	}
	// Closing the input pipe ends idle sessions. While busy SIGTERM cancels the model.
	err = serveRuntime(ctx, bufio.NewReader(os.Stdin), os.Stdout, ask, base, session)
	if err != nil && !errors.Is(err, io.EOF) {
		json.NewEncoder(os.Stdout).Encode(event{Kind: "error", Text: err.Error()})
	}
}
