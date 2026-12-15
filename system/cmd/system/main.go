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
	"skyra/system/kernel/capabilities"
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
	flag.Parse()
	var p node.Program
	if *manifest != "" {
		data, err := os.ReadFile(*manifest)
		if err != nil {
			return err
		}
		p, err = boot.Load(data)
		if err != nil {
			return err
		}
		if p.Revision == "" {
			return errors.New("missing program revision")
		}
		if *inspect {
			fmt.Println(node.Digest(p))
			return nil
		}
	}
	if *auth == "" || *log == "" {
		return errors.New("expected -authority and -journal")
	}
	file, err := filepath.EvalSymlinks(*auth)
	if err != nil {
		return err
	}
	file, err = filepath.Abs(file)
	if err != nil {
		return err
	}
	data, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	var a capabilities.Authority
	if err = json.Unmarshal(data, &a); err != nil {
		return err
	}
	outside := func(path string) error {
		rel, err := filepath.Rel(a.Workspace, path)
		if err != nil || filepath.IsLocal(rel) {
			return errors.New("host files must be outside workspace")
		}
		return nil
	}
	if err = outside(file); err != nil {
		return err
	}
	out := output{json.NewEncoder(os.Stdout)}
	c := boot.Config{Workspace: a.Workspace, Authority: a, Log: *log, Host: out}
	if *claude != "" {
		dir, err := filepath.EvalSymlinks(*claude)
		if err != nil {
			return err
		}
		if err = outside(dir); err != nil {
			return err
		}
		c.Provider = provider.Claude{Directory: dir, Model: provider.NewClaudeModel()}
	}
	w, err := boot.Open(p, c)
	if err != nil {
		return err
	}
	defer w.Close()
	if w.State.ID == "" {
		if *manifest == "" {
			return errors.New("empty journal requires -program")
		}
		err = w.Start(ctx, rand.Text(), a.Human.EntryInput)
	} else {
		err = w.Drive(ctx, nil)
	}
	if errors.Is(err, shell.ErrUnresolved) {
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
