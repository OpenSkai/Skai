package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"skyra/system"
	"skyra/system/host/boot"
	"skyra/system/host/provider"
	"skyra/system/kernel/journal"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
	"skyra/system/runtime/executables/plan"
	"strconv"
)

func planImage(op string) node.Image {
	return node.Pin(fmt.Sprintf("def main(input):\n    return exec(%q,3,input)\n", "plan."+op))
}

// Resume uses the original button's approved scope, never new operation
// arguments from stdin. Directory and saved authority must agree.
func resume(ctx context.Context, args []string, out io.Writer) error {
	if len(args) != 3 && len(args) != 5 {
		return errors.New("expected resume DIRECTORY ID [TRANSACTION CHOICE]")
	}
	id := args[2]
	if id == "." || !filepath.IsLocal(id) || filepath.Base(id) != id {
		return errors.New("invalid Plan ID")
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir, err := filepath.Abs(args[1])
	if err != nil {
		return err
	}
	dir, err = filepath.EvalSymlinks(dir)
	if err != nil {
		return err
	}
	path := filepath.Join(base, "Skyra Studio", "Plan", id)
	if !boot.Outside(dir, filepath.Dir(path)) {
		return errors.New("Plan journal must be outside workspace")
	}
	p, a, err := boot.Approved(path)
	if err != nil {
		return err
	}
	if p.Revision != "plan-3/"+pins.Review {
		return errors.New("built-in review program changed")
	}
	if a.Workspace != dir {
		return errors.New("workspace differs from approval")
	}
	model := provider.Claude{Model: provider.NewClaudeModel()}
	svc := plan.Service{Directory: dir, Revision: p.Intents["revision"], Ask: func(system, input string) (string, error) { return model.Isolated(ctx, system, input) }}
	for _, op := range []string{"challenge", "reconstruct", "verify", "build", "apply"} {
		if p.Images["plan"] == planImage(op) {
			svc.Operation = op
			break
		}
	}
	if svc.Operation == "" {
		return errors.New("unsupported Plan recovery")
	}
	log, err := journal.Open(path + ".jsonl")
	if err != nil {
		return err
	}
	defer log.Close()
	s := shell.Shell{Program: p, Journal: log, Runtime: svc, Notice: func(msg string) { fmt.Fprintln(os.Stderr, msg) }}
	if err = s.Recover(); err != nil {
		return err
	}
	if s.State.ID != id || node.Digest(s.State.Authority) != node.Digest(a) {
		return errors.New("Plan approval mismatch")
	}
	if len(args) == 5 {
		tx, err := strconv.Atoi(args[3])
		if err != nil {
			return err
		}
		if err = s.Decide(tx, run.Decision(args[4])); err != nil {
			return err
		}
	}
	if err = s.Drive(ctx, nil); err != nil {
		if errors.Is(err, shell.ErrUnresolved) {
			_ = json.NewEncoder(os.Stderr).Encode(s.Cards)
		}
		return err
	}
	if s.State.Result.Error != "" {
		return errors.New(s.State.Result.Error)
	}
	_, err = io.WriteString(out, s.State.Result.Value)
	return err
}
