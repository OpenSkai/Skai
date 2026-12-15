package studio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	protocol "skyra/system/host/lease"
	"skyra/system/host/provider"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/handles"
	"skyra/system/kernel/journal"
	"skyra/system/kernel/node"
	"skyra/system/kernel/process"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
	tools "skyra/system/runtime/executables/studio"
	writes "skyra/typesys-prototype/experiment/85-first-writes"
	grants "skyra/typesys-prototype/experiment/capabilities"
	library "skyra/typesys-prototype/experiment/node"
)

type Request struct {
	Definition
	Session, Text, Focus, Wake, Op string
	NativeGo, Resume               bool
	Protocol                       int
}

type Bridge struct {
	Version, Base string
	Lease         *os.File
	out           *json.Encoder
	dir           string
	def           Definition
	machine       shell.Shell
	runtime       tools.Runtime
	pending       reviews
	delivered     []string
}

func (d Definition) program() (node.Program, error) {
	if d.Mode != "think" && d.Mode != "human" && d.Mode != "act" {
		return node.Program{}, errors.New("unknown Studio mode")
	}
	if !filepath.IsAbs(d.Node.Directory) || strings.TrimSpace(d.Node.Goal) == "" || d.Node.Image != "" || len(d.Node.Results) > 0 {
		return node.Program{}, errors.New("invalid Studio entry")
	}
	human, err := grants.New(d.Human)
	if err != nil {
		return node.Program{}, err
	}
	if err = human.Check(d.Node.Executables); err != nil {
		return node.Program{}, err
	}
	ops := []string{"studio.cd"}
	for _, name := range d.Node.Executables {
		if d.Mode == "think" && writes.IsWrite(name) {
			return node.Program{}, errors.New("Think cannot bind workspace writes")
		}
		ops = append(ops, "studio."+name)
	}
	source := editorSource
	caps := []string{"reply", "notify"}
	if d.Mode == "think" {
		source = thinkSource
		caps = append(caps, "model")
		ops = append(ops, "studio.help", "studio.capabilities", "studio.judge")
		if slices.Contains(d.Node.Executables, "ls") && slices.Contains(d.Node.Executables, "cat") {
			ops = append(ops, "studio.tree", "studio.conversion")
		}
	}
	if d.Mode != "act" {
		caps = append(caps, "create")
	}
	n := node.Node{Name: d.Mode, Revision: "1", Directory: ".", Intent: "entry", Image: d.Mode, Capabilities: append(append(caps, ops...), descriptorRights(d.Node.Executables)...), Bindings: []handles.Binding{{FD: 3, Path: ".", Rights: descriptorRights(d.Node.Executables)}}}
	return node.Program{Revision: "studio-1", Root: d.Mode, Entry: d.Mode, Nodes: map[string]node.Node{d.Mode: n}, Images: map[string]node.Image{d.Mode: node.Pin(source)}, Intents: map[string]string{"entry": encode(d)}, Endpoints: map[string]node.Endpoint{"turn": {Host: true, Receivers: []string{d.Mode}}}, Limits: node.Limits{Frames: 1, Processes: 1, Messages: 1, Steps: 100000, Bytes: 64 << 20}}, nil
}

// descriptorRights maps Studio executables to the kernel's closed rights.
func descriptorRights(executables []string) []string {
	rights := []string{"list", "read"}
	for _, name := range []string{"write", "edit", "mkdir"} {
		if slices.Contains(executables, name) {
			rights = append(rights, name)
		}
	}
	return rights
}

type status struct {
	Type string `json:"type"`
	process.Status
	TS string `json:"ts"`
}

func (b *Bridge) Deliver(_ context.Context, d run.Deliver) error {
	if d.Status.Kind != "" {
		return b.out.Encode(status{"status", d.Status, time.Now().UTC().Format(time.RFC3339Nano)})
	}
	// A reply enters the host outbox. Publish only at the committed checkpoint.
	return nil
}

func (b *Bridge) Serve(ctx context.Context, in io.Reader, out io.Writer) error {
	dec := json.NewDecoder(in)
	b.out = json.NewEncoder(out)
	var init Request
	if err := dec.Decode(&init); err != nil {
		return err
	}
	if init.Human == nil {
		return errors.New("missing Human grant list")
	}
	if init.Mode == "think" {
		if init.Protocol != protocol.Version || init.Op != "open" {
			return errors.New("unsupported Studio protocol")
		}
		lock, err := protocol.Acquire(b.Base, init.Session, b.Lease)
		if err != nil {
			return err
		}
		defer lock.Close()
		b.dir = filepath.Join(b.Base, init.Session)
	} else {
		if init.Resume {
			return errors.New("editor has no saved conversation")
		}
		parent := ""
		durable := slices.ContainsFunc(init.Node.Executables, writes.IsWrite)
		if durable {
			parent = filepath.Join(filepath.Dir(b.Base), "Editors")
			if err := os.MkdirAll(parent, 0700); err != nil {
				return err
			}
		}
		dir, err := os.MkdirTemp(parent, "studio-editor-")
		if err != nil {
			return err
		}
		b.dir = dir
		init.Session = filepath.Base(dir)
		// Keep unresolved editor intents for inspection after an interrupted write.
		defer func() {
			if !durable && len(b.machine.State.Outstanding) == 0 {
				os.RemoveAll(dir)
			}
		}()
	}
	canonical, err := filepath.EvalSymlinks(init.Node.Directory)
	if err != nil {
		return err
	}
	storage, err := filepath.EvalSymlinks(b.dir)
	if err != nil {
		return err
	}
	if rel, err := filepath.Rel(canonical, storage); err != nil || filepath.IsLocal(rel) {
		return errors.New("Studio state must be outside the workspace")
	}
	header := filepath.Join(b.dir, "history.json")
	if init.Resume {
		data, err := os.ReadFile(header)
		if err != nil {
			return err
		}
		var saved Definition
		if err = json.Unmarshal(data, &saved); err != nil {
			return err
		}
		if saved.Mode != init.Mode || saved.Node.Directory != init.Node.Directory || !slices.Equal(saved.Node.Executables, init.Node.Executables) || !slices.Equal(saved.Human, init.Human) {
			return errors.New("saved workspace or grants differ")
		}
		init.Definition = saved
	}
	b.def = init.Definition
	p, err := b.def.program()
	if err != nil {
		return err
	}
	human, _ := grants.New(b.def.Human)
	b.pending = reviews{}
	b.delivered = []string{}
	b.runtime = tools.Runtime{Node: b.def.Node, Human: human, Think: init.Mode == "think", Model: provider.Claude{Model: provider.NewClaudeModel(), Directory: filepath.Join(b.dir, "provider")}, Pending: b.pending}
	b.machine = shell.Shell{Program: p, Machine: run.Machine{Interpreter: b.def}, Host: b, Runtime: &b.runtime}
	defer func() {
		if b.runtime.Workspace != nil {
			b.runtime.Workspace.Close()
		}
	}()
	if init.Resume {
		if err = b.restore(init.Session); err != nil {
			return err
		}
	} else {
		if init.Mode == "think" {
			f, err := os.OpenFile(header, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
			if err != nil {
				return err
			}
			err = json.NewEncoder(f).Encode(b.def)
			if err == nil {
				err = f.Sync()
			}
			f.Close()
			if err != nil {
				return err
			}
		}
		if err = b.turn(ctx, init); err != nil {
			return err
		}
	}
	for b.def.Mode != "act" {
		var next Request
		if err = dec.Decode(&next); err != nil {
			return err
		}
		if b.def.Mode == "think" && (next.Protocol != protocol.Version || next.Op != "turn") {
			return errors.New("invalid turn")
		}
		if err = b.turn(ctx, next); err != nil {
			return err
		}
	}
	return nil
}

func (b *Bridge) withJournal(fn func() error) error {
	f, err := journal.Open(filepath.Join(b.dir, "run.jsonl"))
	if err != nil {
		return err
	}
	defer f.Close()
	b.machine.Journal = f
	return fn()
}
func (b *Bridge) restore(id string) error {
	if err := b.withJournal(b.machine.Recover); err != nil {
		return err
	}
	s := b.machine.State
	if s.ID != id || s.Frames[1] == nil {
		return errors.New("missing conversation start")
	}

	f := s.Frames[1]
	if len(s.Outstanding) > 0 || f.Wait.Op != "receive" {
		// Even when reconciliation is required, keep earlier replies visible.
		last := 0
		for i, ex := range f.History {
			if ex.Request.Op == "reply" {
				last = i + 1
			}
		}
		if last > 0 {
			if err := b.render(f.Input, f.History[:last], true); err != nil {
				return err
			}
		}
		if len(s.Outstanding) > 0 {
			return fmt.Errorf("%w in %s", shell.ErrUnresolved, b.dir)
		}
		return errors.New("interrupted before a complete turn checkpoint")
	}
	if err := b.render(f.Input, f.History, true); err != nil {
		return err
	}
	// Decision files may have changed since the last committed turn. They
	// affect the inspector now and enter model context only on a new turn.
	for _, d := range b.pending.read(b.def.Node.Directory) {
		if err := b.out.Encode(event{Kind: "review_update", Decision: &d}); err != nil {
			return err
		}
	}
	return b.out.Encode(event{Kind: "ready", Delivered: &b.delivered, State: node.Digest(s)})
}

func (b *Bridge) turn(ctx context.Context, r Request) error {
	if r.Wake == "" && strings.TrimSpace(r.Text) == "" {
		return errors.New("empty input")
	}
	if r.Focus != "" && !filepath.IsLocal(r.Focus) {
		return errors.New("invalid focus")
	}
	if b.runtime.Workspace == nil {
		w, err := writes.OpenAt(nil, b.def.Node)
		if err != nil {
			return err
		}
		b.runtime.Workspace = w
	}
	updates := b.pending.updates(b.def.Node.Directory)
	if r.Wake != "" {
		valid := false
		for _, d := range updates {
			if d.ID == r.Wake && d.Status == "accepted" {
				valid = true
			}
		}
		if !valid || r.Text != "" || r.Focus != "" {
			return errors.New("expected a new accepted decision")
		}
	}
	input := encode(Turn{Text: r.Text, Focus: r.Focus, NativeGo: r.NativeGo, Wake: r.Wake, Version: b.Version, Decisions: updates})
	b.runtime.Native = r.NativeGo
	var e run.Event
	from := 0
	if b.machine.State.ID == "" {
		p := b.machine.Program
		ops := p.Nodes[p.Entry].Capabilities
		workspace := b.def.Node.Directory
		a := capabilities.Authority{Workspace: workspace, Allowed: ops, Human: capabilities.Approval{Workspace: workspace, Program: node.Digest(p), Grants: ops, EntryInput: input}}
		e.Start = &run.Start{ID: r.Session, Input: input, Authority: a}
	} else {
		from = len(b.machine.State.Frames[1].History)
		e.Message = &run.Message{Endpoint: "turn", Value: input}
	}
	if err := b.withJournal(func() error { return b.machine.Drive(ctx, &e) }); err != nil {
		return err
	}
	state := b.machine.State
	if state.Result.Error != "" {
		return errors.New(state.Result.Error)
	}
	if from > 0 {
		input = ""
	}
	return b.render(input, state.Frames[1].History[from:], false)
}

func (b *Bridge) render(input string, history []process.Exchange, replay bool) error {
	begin := func(raw string) error {
		var turn Turn
		if err := json.Unmarshal([]byte(raw), &turn); err != nil {
			return err
		}
		for _, d := range turn.Decisions {
			delete(b.pending, d.ID)
			b.delivered = append(b.delivered, d.ID)
			if err := b.out.Encode(event{Kind: "review_update", Decision: &d}); err != nil {
				return err
			}
		}
		if replay && turn.Wake == "" {
			return b.out.Encode(event{Kind: "user", Text: turn.Text})
		}
		return nil
	}
	if input != "" {
		if err := begin(input); err != nil {
			return err
		}
	}
	for _, ex := range history {
		q := ex.Request
		var ev event
		switch q.Op {
		case "receive":
			if err := begin(ex.Outcome.Value); err != nil {
				return err
			}
			continue
		case "notify":
			if replay {
				if err := b.out.Encode(status{"status", q.Status, ""}); err != nil {
					return err
				}
			}
			continue
		case "model":
			continue
		case "reply":
			if err := json.Unmarshal([]byte(q.Value), &ev); err != nil {
				return err
			}
			ev.State = node.Digest(b.machine.State)
			ev.Delivered = &b.delivered
		default:
			var c tools.Call
			var o library.Observation
			if err := json.Unmarshal([]byte(q.Value), &c); err != nil {
				return err
			}
			if ex.Outcome.Error != "" {
				o.Exit = 1
				o.Stderr = ex.Outcome.Error
			} else if err := json.Unmarshal([]byte(ex.Outcome.Value), &o); err != nil {
				return err
			}
			ev = execEvent(c.Exec, o)
			if ev.Proposal != nil {
				b.pending[ev.Proposal.ID] = ev.Proposal
			}
		}
		if err := b.out.Encode(ev); err != nil {
			return err
		}
	}
	return nil
}
