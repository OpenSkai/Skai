// Command system serves one approved run. Standard input carries endpoint
// messages only. Authority comes from a separate trusted host file.
package main

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"skyra/system/host/boot"
	"skyra/system/host/provider"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
)

type output struct{ *json.Encoder }

func (o output) Deliver(_ context.Context, d run.Deliver) error {
	if d.Status.Kind != "" {
		return o.Encode(d.Status)
	}
	return o.Encode(struct{ Kind, Text string }{"reply", d.Reply})
}

func main() {
	if err := serve(context.Background()); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func serve(ctx context.Context) error {
	manifest := flag.String("program", "", "resolved manifest for a new run (omit for recovery)")
	inspect := flag.Bool("digest", false, "print program digest and exit")
	auth := flag.String("authority", "", "trusted host authority JSON")
	log := flag.String("journal", "", "absolute system journal path")
	claude := flag.String("claude-dir", "", "dedicated Claude session directory (optional)")
	tx := flag.Int("resolve", 0, "interrupted transaction to resolve")
	choice := flag.String("choice", "", "keep, retry or abandon")
	flag.Parse()
	var p node.Program
	if *manifest != "" {
		var err error
		if p, err = boot.ReadProgram(*manifest); err != nil {
			return err
		}
		if *inspect {
			fmt.Println(node.Digest(p))
			return nil
		}
	}
	if *auth == "" || *log == "" {
		return errors.New("expected -authority and -journal")
	}
	a, err := boot.ReadAuthority(*auth)
	if err != nil {
		return err
	}
	out := output{json.NewEncoder(os.Stdout)}
	c := boot.Config{Workspace: a.Workspace, Authority: a, Log: *log, Host: out}
	if *claude != "" {
		dir, err := filepath.EvalSymlinks(*claude)
		if err != nil {
			return err
		}
		if !boot.Outside(a.Workspace, dir) {
			return errors.New("host files must be outside workspace")
		}
		c.Provider = provider.Claude{Directory: dir, Model: provider.NewClaudeModel()}
	}
	w, err := boot.Open(p, c)
	if err != nil {
		return err
	}
	defer w.Close()
	w.Notice = func(msg string) { fmt.Fprintln(os.Stderr, msg) }
	if *tx != 0 {
		if _, ok := w.State.Outstanding[*tx]; !ok {
			return errors.New("transaction is not outstanding")
		}
		if err = w.Decide(*tx, run.Decision(*choice)); err != nil {
			return err
		}
	}
	if w.State.ID == "" {
		if *manifest == "" {
			return errors.New("empty journal requires -program")
		}
		err = w.Start(ctx, rand.Text(), a.Human.EntryInput)
	} else {
		err = w.Drive(ctx, nil)
	}
	if errors.Is(err, shell.ErrUnresolved) {
		if e := json.NewEncoder(os.Stderr).Encode(w.Cards); e != nil {
			return e
		}
		return fmt.Errorf("%w in run %s", err, w.State.ID)
	}
	if err != nil {
		return err
	}
	dec := json.NewDecoder(os.Stdin)
	for !w.State.Complete {
		var m run.Message
		if err = dec.Decode(&m); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		if m.Sender != 0 {
			return errors.New("invalid host sender")
		}
		if err = w.Send(ctx, m.Endpoint, m.Value); err != nil {
			return err
		}
	}
	if err = out.Encode(w.State.Result); err != nil {
		return err
	}
	if w.State.Result.Error != "" {
		return errors.New("run failed")
	}
	return nil
}
