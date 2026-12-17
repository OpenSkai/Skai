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
	"sync"
	"time"

	"skai/system/host/boot"
	protocol "skai/system/host/lease"
	"skai/system/host/provider"
	"skai/system/kernel/capabilities"
	"skai/system/kernel/node"
	"skai/system/kernel/process"
	"skai/system/kernel/run"
	"skai/system/kernel/shell"
	"skai/system/runtime/executables"
)

// Request is one line from the desktop.
type Request struct {
	Definition
	Protocol          int
	Op, Session, Text string
	Paper             *Paper
	Resume, Recover   bool
	Transaction       int
	Level             int
	Choice            run.Decision
}

// event is one line to the desktop.
type event struct {
	Origin        *Point     `json:"position,omitempty"`
	MessageHandle int        `json:"messageHandle,omitempty"`
	UserHandle    int        `json:"userHandle,omitempty"`
	Placement     *Placement `json:"placement,omitempty"`
	Kind          string     `json:"kind"`
	Text          string     `json:"text"`
	Output        string     `json:"output,omitempty"`
	State         string     `json:"state,omitempty"`
	Transaction   int        `json:"transaction,omitempty"`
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
	mu         sync.Mutex
	// seen is how much of Think's history went out as steps.
	seen, asked int
}

// send writes one line. Deliveries and steps arrive from the shell's
// goroutines during a drive.
func (b *Bridge) send(v any) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.out.Encode(v)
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
	return b.send(status{"status", d.Status, time.Now().UTC().Format(time.RFC3339Nano)})
}

// step streams each exchange Think's frame commits during a turn, and
// each model call as it starts, as status lines.
func (b *Bridge) step(r run.Run) {
	f := r.Frames[1]
	if b.recovering || f == nil {
		return
	}
	now := time.Now().UTC().Format(time.RFC3339Nano)
	for i, ex := range f.History.Since(b.seen) {
		q, line := ex.Request, process.Status{Seq: b.seen + i + 1, Kind: ex.Request.Op}
		switch {
		case q.Op == "model":
			var reply struct{ Program string }
			line.Text = "replied"
			if json.Unmarshal([]byte(ex.Outcome.Value), &reply) == nil && reply.Program != "" {
				line.Text = "wrote a program"
			}
		case q.Level > 0:
			line.Text, line.Ref = call(q), fmt.Sprintf("$%d", q.Level)
			if ex.Outcome.Error != "" {
				line.Text += " · " + ex.Outcome.Error
			}
		default:
			continue
		}
		_ = b.send(status{"status", line, now})
	}
	b.seen = f.HistoryLen
	if f.Wait.Op == "model" && b.asked != f.HistoryLen+1 {
		b.asked = f.HistoryLen + 1
		_ = b.send(status{"status", process.Status{Seq: b.asked, Kind: "model", Text: "asking Claude"}, now})
	}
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
		if b.def.Mode == "think" && next.Protocol != protocol.Version {
			return errors.New("invalid turn")
		}
		switch {
		case b.def.Mode != "think" || next.Op == "turn":
			err = b.turn(ctx, next)
		case next.Op == "handle":
			err = b.handle(next.Level)
		case next.Op == "context":
			err = b.window()
		default:
			err = errors.New("invalid turn")
		}
		if err != nil {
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
		model = provider.Claude{Model: provider.NewClaudeModel(), Directory: dir, Paper: b.def.Mode == "think"}
	}
	w, err := boot.Open(p, boot.Config{Workspace: b.workspace, Log: filepath.Join(b.dir, "run.jsonl"), Authority: a, Provider: model, Host: b})
	if err != nil {
		return err
	}
	b.worker = w
	w.Committed = b.step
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
	if b.def.Mode == "think" {
		input = init.input()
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

func (b *Bridge) turn(ctx context.Context, next Request) error {
	text := next.Text
	if !trimmed(text) {
		return errors.New("empty input")
	}
	if b.def.Mode == "think" {
		text = next.input()
	}
	from := b.worker.State.Frames[1].HistoryLen
	b.seen = from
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
			if err := b.replayUsers(ex.Outcome.Value); err != nil {
				return err
			}
			continue
		case q.Op == "notify" && replay:
			e = status{Type: "status", Status: q.Status}
		case q.Op == "reply" && b.def.Mode == "think":
			answer := replyEvent(q.Value)
			answer.State = b.worker.State.Digest
			e = answer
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
		if err = b.replayUsers(f.Input); err != nil {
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

// handle answers what Think's frame holds as $n. Lookups never drive the
// run, and a failed one is reported in its answer, not as a session error.
func (b *Bridge) handle(n int) error {
	s := b.worker.State
	f := s.Frames[1]
	h := handle{Kind: "handle", Level: n, Error: "unknown handle"}
	if n >= 1 {
		h = explain(f, n)
	}
	if h.Origin == "tool" {
		root, err := os.OpenRoot(b.workspace)
		if err == nil {
			defer root.Close()
			for _, ex := range f.History.All() {
				if ex.Request.Level == n {
					h.fresh(f, root, ex.Request.Op == "cat" && ex.Outcome.Error == "", ex.Outcome.Value)
					break
				}
			}
		}
	}
	h.State = s.Digest
	return b.send(h)
}

// window answers with the model's context as the Claude CLI last sent it.
func (b *Bridge) window() error {
	s := b.worker.State
	w := window{Kind: "window", State: s.Digest}
	if id := s.Conversations[1].Session.ID; id == "" {
		w.Error = "Think has not started a Claude session yet."
	} else if t, err := provider.Transcript(id); err != nil {
		w.Error = err.Error()
	} else {
		w.Window = t
	}
	return b.send(w)
}
