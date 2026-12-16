package studio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"skyra/system/host/boot"
	protocol "skyra/system/host/lease"
	"skyra/system/host/provider"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/node"
	"skyra/system/kernel/process"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
	"skyra/system/runtime/executables"
)

// Request is one line from the desktop.
type Request struct {
	Definition
	Protocol          int
	Op, Session, Text string
	Resume, Recover   bool
	Transaction       int
	Choice            run.Decision
}

// event is one line to the desktop.
type event struct {
	Kind        string `json:"kind"`
	Text        string `json:"text"`
	Output      string `json:"output,omitempty"`
	State       string `json:"state,omitempty"`
	Transaction int    `json:"transaction,omitempty"`
}

type status struct {
	Type string `json:"type"`
	process.Status
	TS string `json:"ts,omitempty"`
}

type Bridge struct {
	Version, Base string
	Lease         *os.File
	// Provider answers model requests. Nil means Claude in a session
	// directory under the conversation's host state.
	Provider executables.Provider

	def        Definition
	dir        string
	workspace  string
	out        *json.Encoder
	worker     *boot.Worker
	recovering bool
	started    bool
}

// EditorTerminal tells the desktop an editor channel is finished, so it
// can clear its recovery marker. Only used on an error response.
func (b *Bridge) EditorTerminal() bool {
	if b.def.Mode == "think" {
		return false
	}
	return !b.started || b.worker != nil && b.worker.State.Complete
}

// Deduplicates lets recovery repeat a delivery the journal never confirmed.
// The bridge renders replies from committed history, so a repeat is silent.
func (b *Bridge) Deduplicates() bool { return b.recovering }

// Deliver streams status updates as they happen. Replies wait for the
// committed checkpoint, where render projects them from the journal.
func (b *Bridge) Deliver(_ context.Context, d run.Deliver) error {
	if b.recovering || d.Status.Kind == "" {
		return nil
	}
	return b.out.Encode(status{"status", d.Status, time.Now().UTC().Format(time.RFC3339Nano)})
}

func (b *Bridge) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	dec := json.NewDecoder(in)
	b.out = json.NewEncoder(out)
	var init Request
	if err := dec.Decode(&init); err != nil {
		return err
	}
	b.def = init.Definition
	if init.Human == nil {
		return errors.New("missing Human grant list")
	}
	if init.Mode == "think" && (init.Protocol != protocol.Version || init.Op != "open") {
		return errors.New("unsupported Studio protocol")
	}
	lock, err := b.claim(&init)
	if err != nil {
		return err
	}
	defer lock.Close()
	if b.workspace, err = filepath.EvalSymlinks(init.Node.Directory); err != nil {
		return err
	}
	storage, err := filepath.EvalSymlinks(b.dir)
	if err != nil {
		return err
	}
	if !boot.Outside(b.workspace, storage) {
		return errors.New("Studio state must be outside the workspace")
	}
	p, err := b.def.program()
	if err != nil {
		return err
	}
	defer func() {
		if b.worker != nil {
			b.worker.Close()
		}
	}()
	if init.Resume {
		err = b.restore(ctx, p, init, dec)
	} else {
		err = b.first(ctx, p, init)
	}
	if err != nil {
		return err
	}
	for b.def.Mode != "act" && !b.worker.State.Complete {
		var next Request
		if err = dec.Decode(&next); err != nil {
			return err
		}
		if b.def.Mode == "think" && (next.Protocol != protocol.Version || next.Op != "turn") {
			return errors.New("invalid turn")
		}
		if err = b.turn(ctx, next.Text); err != nil {
			return err
		}
	}
	return nil
}

// claim locks the conversation's host state directory. Think and
// write-enabled editors keep theirs for recovery. A read-only editor's
// directory is removed when it closes cleanly.
func (b *Bridge) claim(init *Request) (io.Closer, error) {
	base := b.Base
	if init.Mode != "think" {
		base = filepath.Join(filepath.Dir(b.Base), "Editors")
	}
	if init.Session == "" {
		if init.Resume || init.Mode == "think" {
			return nil, errors.New("missing durable session")
		}
		if err := os.MkdirAll(base, 0700); err != nil {
			return nil, err
		}
		dir, err := os.MkdirTemp(base, "studio-editor-")
		if err != nil {
			return nil, err
		}
		b.dir = dir
		init.Session = filepath.Base(dir)
		return cleanup{b, mutates(init.Node.Executables)}, nil
	}
	lease := b.Lease
	if init.Mode != "think" {
		lease = nil
	}
	lock, err := protocol.Acquire(base, init.Session, lease)
	if err != nil {
		return nil, err
	}
	b.dir = filepath.Join(base, init.Session)
	return lock, nil
}

type cleanup struct {
	b       *Bridge
	durable bool
}

// Keep unresolved editor intents for inspection after an interrupted write.
func (c cleanup) Close() error {
	if c.durable || c.b.worker != nil && len(c.b.worker.State.Outstanding) > 0 {
		return nil
	}
	return os.RemoveAll(c.b.dir)
}

func (b *Bridge) open(p node.Program, a capabilities.Authority) error {
	model := b.Provider
	if model == nil {
		dir := filepath.Join(b.dir, "provider")
		if err := os.MkdirAll(dir, 0700); err != nil {
			return err
		}
		model = provider.Claude{Model: provider.NewClaudeModel(), Directory: dir}
	}
	w, err := boot.Open(p, boot.Config{Workspace: b.workspace, Log: filepath.Join(b.dir, "run.jsonl"), Authority: a, Provider: model, Host: b})
	if err != nil {
		return err
	}
	b.worker = w
	// A supervised conversation locks its journal only while it drives.
	return w.Release()
}

// first writes the approval for this program and its first input, reads it
// back through the same loader the system command uses, and starts the run.
func (b *Bridge) first(ctx context.Context, p node.Program, init Request) error {
	input := init.Text
	if !trimmed(input) {
		return errors.New("empty input")
	}
	if err := boot.WriteApproved(b.dir, p, approve(p, b.workspace, input)); err != nil {
		return err
	}
	// The desktop's History lists conversations by this header.
	if b.def.Mode == "think" {
		header, err := json.Marshal(b.def)
		if err == nil {
			err = os.WriteFile(filepath.Join(b.dir, "history.json"), header, 0600)
		}
		if err != nil {
			return err
		}
	}
	p, a, err := boot.Approved(b.dir)
	if err != nil {
		return err
	}
	if err = b.open(p, a); err != nil {
		return err
	}
	b.started = true
	if err = b.worker.Hold(func() error { return b.worker.Start(ctx, init.Session, input) }); err != nil {
		return err
	}
	return b.checkpoint(0)
}

func (b *Bridge) turn(ctx context.Context, text string) error {
	if !trimmed(text) {
		return errors.New("empty input")
	}
	from := b.worker.State.Frames[1].HistoryLen
	if err := b.worker.Hold(func() error { return b.worker.Send(ctx, Endpoint, text) }); err != nil {
		return err
	}
	return b.checkpoint(from)
}

// checkpoint publishes what the run committed since from: Think's replies,
// an editor's results, or the run's error.
func (b *Bridge) checkpoint(from int) error {
	s := b.worker.State
	if s.Result.Error != "" {
		return errors.New(s.Result.Error)
	}
	if err := b.render(s.Frames[1].History.Since(from), false); err != nil {
		return err
	}
	if b.def.Mode == "act" && s.Complete {
		return b.out.Encode(event{Kind: "end", Text: "done", Output: s.Result.Value, State: s.Digest})
	}
	return nil
}

func (b *Bridge) render(history []process.Exchange, replay bool) error {
	for _, ex := range history {
		q := ex.Request
		var e any
		switch {
		case q.Op == "receive" && replay && b.def.Mode == "think":
			e = event{Kind: "user", Text: ex.Outcome.Value}
		case q.Op == "notify" && replay:
			e = status{Type: "status", Status: q.Status}
		case q.Op == "reply" && b.def.Mode == "think":
			e = event{Kind: "reply", Text: q.Value, State: b.worker.State.Digest}
		case q.Op == "reply":
			e = event{Kind: "end", Text: "done", Output: q.Value, State: b.worker.State.Digest}
		default:
			continue
		}
		if err := b.out.Encode(e); err != nil {
			return err
		}
	}
	return nil
}

// restore reopens a saved run. The Human's toggles must still produce the
// approved program; a change needs a new conversation. With Recover set,
// interrupted work is repeated or put to the person before rendering.
func (b *Bridge) restore(ctx context.Context, p node.Program, init Request, dec *json.Decoder) error {
	saved, a, err := boot.Approved(b.dir)
	if err != nil {
		return err
	}
	if node.Digest(saved) != node.Digest(p) || a.Workspace != b.workspace {
		return errors.New("workspace or grants changed since approval; start a new conversation")
	}
	if err = b.open(saved, a); err != nil {
		return err
	}
	b.started = true
	s := b.worker.State
	if s.ID != init.Session || s.Frames[1] == nil {
		return errors.New("missing conversation start")
	}
	if init.Recover && !s.Complete {
		if err = b.recover(ctx, dec); err != nil {
			return err
		}
		s = b.worker.State
	}
	if len(s.Outstanding) > 0 {
		return fmt.Errorf("%w in %s", shell.ErrUnresolved, b.dir)
	}
	f := s.Frames[1]
	if !s.Complete && f.Wait.Op != "receive" {
		return errors.New("interrupted before a complete turn checkpoint")
	}
	if b.def.Mode == "think" {
		if err = b.out.Encode(event{Kind: "user", Text: f.Input}); err != nil {
			return err
		}
	}
	if err = b.render(f.History.All(), true); err != nil {
		return err
	}
	if b.def.Mode == "act" && s.Complete {
		return b.checkpoint(f.HistoryLen)
	}
	return b.out.Encode(event{Kind: "ready", State: s.Digest})
}

// recover drives interrupted work. The kernel repeats what is safe and
// checks witnesses; each remaining decision goes to the person.
func (b *Bridge) recover(ctx context.Context, dec *json.Decoder) error {
	b.recovering = true
	defer func() { b.recovering = false }()
	b.worker.Notice = func(msg string) { _ = b.out.Encode(event{Kind: "notice", Text: msg}) }
	for {
		err := b.worker.Hold(func() error { return b.worker.Drive(ctx, nil) })
		if !errors.Is(err, shell.ErrUnresolved) {
			return err
		}
		tx := slices.Min(slices.Collect(maps.Keys(b.worker.Cards)))
		c := b.worker.Cards[tx]
		msg := fmt.Sprintf("Frame %d · %s %s", c.Frame, c.Operation, c.Path)
		if c.Before != "" {
			msg += fmt.Sprintf("\nExpected before  %s\nExpected after  %s\nFile now  %s", c.Before, c.After, c.Current)
		}
		if err = b.out.Encode(event{Kind: "recovery", Text: msg, Transaction: tx, State: b.worker.State.Digest}); err != nil {
			return err
		}
		var req Request
		if err = dec.Decode(&req); err != nil {
			return err
		}
		if req.Op != "resolve" || req.Transaction != tx {
			return errors.New("unexpected recovery decision")
		}
		if err = b.worker.Hold(func() error { return b.worker.Decide(tx, req.Choice) }); err != nil {
			return err
		}
	}
}
