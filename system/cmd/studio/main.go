package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/signal"
	protocol "skyra/system/host/lease"
	"skyra/system/host/studio"
	"syscall"
)

var runtimeVersion = "system-1"

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer cancel()
	go func() { <-ctx.Done(); os.Stdin.Close() }()
	base, err := protocol.Base()
	b := studio.Bridge{Base: base, Version: runtimeVersion}
	if len(os.Args) == 3 && os.Args[1] == "--supervised" {
		syscall.CloseOnExec(3)
		b.Lease = os.NewFile(3, "lease")
		if err == nil {
			err = json.NewEncoder(os.Stdout).Encode(protocol.Hello{Protocol: protocol.Version, Version: runtimeVersion})
		}
	}
	if err == nil {
		err = b.Serve(ctx, os.Stdin, os.Stdout)
	}
	if err != nil && !errors.Is(err, io.EOF) && ctx.Err() == nil {
		json.NewEncoder(os.Stdout).Encode(map[string]any{"kind": "error", "text": err.Error(), "terminal": b.EditorTerminal()})
	}
}
