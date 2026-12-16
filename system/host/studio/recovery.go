package studio

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	protocol "skyra/system/host/lease"
	"skyra/system/kernel/process"
	"skyra/system/kernel/shell"
	"skyra/system/runtime/executables/studio/writes"
	"slices"
)

// Only the active, leased worker can enter here. Replacement candidates
// must reach the same checkpoint using journal replay alone.
func (b *Bridge) resume(ctx context.Context, dec *json.Decoder, input string, history []process.Exchange) error {
	b.recovering = true
	defer func() { b.recovering = false }()
	for _, ex := range history {
		if ex.Request.Op == "receive" {
			input = ex.Outcome.Value
		}
	}
	var turn Turn
	if err := json.Unmarshal([]byte(input), &turn); err != nil {
		return err
	}
	b.runtime.Native = turn.NativeGo
	w, err := writes.OpenAt(nil, b.def.Node)
	if err != nil {
		return err
	}
	b.runtime.Workspace = w
	b.machine.Notice = func(msg string) { _ = b.out.Encode(event{Kind: "notice", Text: msg}) }
	for {
		err = b.withJournal(func() error { return b.machine.Drive(ctx, nil) })
		if !errors.Is(err, shell.ErrUnresolved) {
			return err
		}
		id := slices.Min(slices.Collect(maps.Keys(b.machine.Cards)))
		c := b.machine.Cards[id]
		msg := fmt.Sprintf("Frame %d · %s %s", c.Frame, c.Operation, c.Path)
		if c.Before != "" {
			msg += fmt.Sprintf("\nExpected before  %s\nExpected after  %s\nFile now  %s", c.Before, c.After, c.Current)
		}
		if err = b.out.Encode(map[string]any{"kind": "recovery", "transaction": id, "text": msg, "state": b.machine.State.Digest}); err != nil {
			return err
		}
		var req Request
		if err = dec.Decode(&req); err != nil {
			return err
		}
		if req.Protocol != protocol.Version || req.Op != "resolve" || req.Transaction != id {
			return errors.New("unexpected recovery decision")
		}
		if err = b.withJournal(func() error { return b.machine.Decide(id, req.Choice) }); err != nil {
			return err
		}
	}
}
