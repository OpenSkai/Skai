// Studio uses one private stdio connection per node. No web server or shared state.
package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"time"

	"skyra/typesys-prototype/act"
	"skyra/typesys-prototype/drive"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	policy "skyra/typesys-prototype/experiment/81-image-context"
	refs "skyra/typesys-prototype/experiment/82-think-references"
	writes "skyra/typesys-prototype/experiment/85-first-writes"
	selective "skyra/typesys-prototype/experiment/88-selective-context"
	review "skyra/typesys-prototype/experiment/90-intent-review"
	"skyra/typesys-prototype/experiment/91-runtime-supervisor/protocol"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

var runtimeVersion = "91"
var supervised bool

type request struct {
	Focus   string
	Human   []string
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
	State   string        `json:"state,omitempty"`
	Context *refs.Context `json:"context,omitempty"`
	Cwd     string        `json:"cwd,omitempty"`
	Origin  string        `json:"origin,omitempty"`
	Argv    []string      `json:"argv,omitempty"`
	Dropped int           `json:"dropped,omitempty"`
	Kind    string        `json:"kind"`
	Text    string        `json:"text"`
	Exit    int           `json:"exit"`
	Output  string        `json:"output,omitempty"`
}

func serve(ctx context.Context, in io.Reader, out io.Writer, ask func(string, string) (string, error)) error {
	return serveRuntime(ctx, in, out, ask, "", nil)
}

func execEvent(e node.Exec, result node.Observation) event {
	if len(e.Argv) == 4 && e.Argv[0] == "judge" {
		e.Argv = e.Argv[:3]
	}
	if len(e.Argv) == 3 && e.Argv[0] == "tree" && result.Exit == 0 {
		var page struct{ Nodes []json.RawMessage }
		// Older journals stored the bare row array.
		if json.Unmarshal([]byte(result.Stdout), &page) == nil || json.Unmarshal([]byte(result.Stdout), &page.Nodes) == nil {
			result.Stdout = fmt.Sprintf("%d project nodes held. See the reply context for full results.", len(page.Nodes))
		}
	}
	return event{Kind: "exec", Cwd: e.Directory, Origin: result.Origin, Argv: e.Argv, Text: strings.Join(e.Argv, " "), Exit: result.Exit, Output: result.Stdout + result.Stderr}
}

func serveRuntime(ctx context.Context, in io.Reader, out io.Writer, ask func(string, string) (string, error), base string, provider *drive.ClaudeSession) error {
	return serveWithCatalog(ctx, in, out, ask, base, provider, capabilities.Human.Exec)
}

// Only the trusted host constructs argv for the bundled catalog. The model
// cannot select a path, supply a grant list or invoke a named command here.
func bundledCatalog(ctx context.Context) func(capabilities.Human, node.Exec) node.Observation {
	return func(h capabilities.Human, e node.Exec) node.Observation {
		if len(e.Argv) != 1 || e.FlagCount != 0 {
			return h.Exec(e)
		}
		self, err := os.Executable()
		if err != nil {
			return node.Observation{Exit: 1, Stderr: err.Error()}
		}
		binary := filepath.Join(filepath.Dir(self), "skyra-capabilities")
		if supervised {
			binary = os.Args[2]
		}
		cmd := exec.CommandContext(ctx, binary, "--allow="+strings.Join(h.Names(), ","))
		cmd.Env = []string{}
		data, err := cmd.Output()
		if err != nil {
			return node.Observation{Exit: 1, Stderr: err.Error()}
		}
		return node.Observation{Stdout: string(data)}
	}
}

func serveWithCatalog(ctx context.Context, in io.Reader, out io.Writer, ask func(string, string) (string, error), base string, provider *drive.ClaudeSession, catalog func(capabilities.Human, node.Exec) node.Observation) error {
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
	if r.Human == nil {
		r.Human = r.Node.Executables
	}
	human, err := capabilities.New(r.Human)
	if err != nil {
		return err
	}
	if err = human.Check(r.Node.Executables); err != nil {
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
			saved := log.Human
			if saved == nil {
				saved = log.Node.Executables
			}
			prior, err := capabilities.New(saved)
			if err != nil || !reflect.DeepEqual(prior.Names(), human.Names()) {
				return errors.New("saved human capabilities do not match")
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
	var shell *writes.Shell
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
		shell, err = writes.OpenAt(nil, r.Node)
		return err
	}
	var model *drive.ClaudeModel
	if provider != nil {
		model = provider.Model
	}
	effects := selective.Effects{Versioned: true, Node: r.Node, Ask: selective.Isolated(ctx, model)}
	observe := func(e node.Exec) node.Observation {
		var result node.Observation
		if r.Mode == "think" && len(e.Argv) > 0 && e.Argv[0] == capabilities.Command {
			result = catalog(human, e)
		} else if r.Mode == "think" && len(e.Argv) > 0 && (e.Argv[0] == "judge" || e.Argv[0] == "tree") {
			result = effects.Exec(e)
		} else if r.Mode == "think" {
			result = shell.ExecHeld(e)
		} else {
			result = shell.Exec(e)
		}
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
	case "act", "human":
		if err := open(); err != nil {
			return err
		}
		image := policy.Act()
		if r.Mode == "human" {
			image = policy.Human()
		}
		core, err := images.Boot(r.Node, image, writes.Names()...)
		if err != nil {
			return err
		}
		for {
			result, err := core.Run(r.Text, images.Driver{Exec: observe, Notify: notices.Emit})
			if err != nil {
				return err
			}
			end := result.End
			if end.Refusal != nil {
				return fmt.Errorf("line %d · %w", end.Line, end.Refusal)
			}
			output := end.Final
			if r.Mode == "human" {
				frame := core.Snapshot()
				if len(frame.Returned) > 0 {
					output = strings.Join(frame.Returned, "\n") + "\n" + output
				}
				output += fmt.Sprintf("\nNext reference $%d", frame.Next)
			}
			if err = write(event{Dropped: result.Dropped, Kind: "end", Text: end.Kind, Output: output}); err != nil || r.Mode == "act" {
				return err
			}
			var follow struct{ Text string }
			if err = decoder.Decode(&follow); err != nil {
				return err
			}
			r.Text = follow.Text
		}
	case "think":
		core, err := review.Boot(r.Node, human)
		if err != nil {
			return err
		}
		// Hash the actual restored frame and visible bindings, not just the input journal.
		checkpoint := func(turn int) string {
			if !supervised {
				return ""
			}
			f := core.Snapshot()
			h := sha256.New()
			if err := json.NewEncoder(h).Encode([]any{turn, f, f.Selection.Focus, core.Bindings()}); err != nil {
				return ""
			}
			return fmt.Sprintf("%x", h.Sum(nil))
		}
		prefix := ""
		from, turn := 1, 0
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
					if err = write(event{Kind: "reply", Text: t.Reply, Dropped: t.Dropped, Context: t.context}); err != nil {
						return err
					}
				}
				from = core.Snapshot().Next
				turn = len(log.Turns)
				if err = write(event{Kind: "ready", State: checkpoint(turn)}); err != nil {
					return err
				}
			}
			log.Version = 1
			log.Node = r.Node
			log.Human = human.Names()
			log.System = core.System()
		}
		for {
			if r.Resume {
				var follow struct{ Text, Focus string }
				if err = decoder.Decode(&follow); err != nil {
					return err
				}
				r.Text = follow.Text
				r.Focus = follow.Focus
			}
			effects = selective.Effects{Versioned: true, Node: r.Node, Ask: selective.Isolated(ctx, model)}
			core.SetVersion(runtimeVersion)
			if err := core.SetFocus(r.Focus); err != nil {
				return err
			}
			r.Resume = true
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err = open(); err != nil {
				return err
			}
			if log != nil {
				recording = &turnRecord{RuntimeVersion: runtimeVersion, User: r.Text, Focus: r.Focus, ImageSHA256: core.ImageSHA256()}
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
			result, err := core.Run(r.Text, images.Driver{Ask: liveAsk, Exec: observe, Notify: notices.Emit})
			reply := result.Message
			notices.Dropped = result.Dropped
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
			turn++
			snapshot := refs.Capture(core, from, turn)
			from = snapshot.Next
			if err = write(event{State: checkpoint(turn), Dropped: notices.Dropped, Kind: "reply", Text: reply, Context: snapshot}); err != nil {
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
	base, err := protocol.Base()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "--supervised" {
		supervised = true
		syscall.CloseOnExec(3)
		if err := json.NewEncoder(os.Stdout).Encode(protocol.Hello{Protocol: protocol.Version, Version: runtimeVersion}); err != nil {
			return
		}
	}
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
	err = serveWithCatalog(ctx, bufio.NewReader(os.Stdin), os.Stdout, ask, base, session, bundledCatalog(ctx))
	if err != nil && !errors.Is(err, io.EOF) {
		json.NewEncoder(os.Stdout).Encode(event{Kind: "error", Text: err.Error()})
	}
}
