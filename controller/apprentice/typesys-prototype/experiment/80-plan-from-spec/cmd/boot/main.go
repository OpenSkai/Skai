package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"skyra/typesys-prototype/drive"
	plan "skyra/typesys-prototype/experiment/80-plan-from-spec"
	"skyra/typesys-prototype/experiment/capabilities"
)

// inspect decodes the exact source Studio is previewing without opening a workspace.
func inspect(in io.Reader, out io.Writer) error {
	data, err := io.ReadAll(in)
	if err != nil {
		return err
	}
	tree, err := plan.Load(data)
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(tree)
}

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--inspect" {
		if err := inspect(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	human := capabilities.Readers()
	args := os.Args
	if len(args) > 1 && strings.HasPrefix(args[1], "--allow=") {
		var err error
		human, err = capabilities.ParseAllow(args[1])
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		args = args[1:]
	}
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: skyra-boot plan path/to/spec.md | skyra-boot path/to/tree.yaml")
		os.Exit(2)
	}
	loader := plan.NewLoaderFor(human, session)
	loader.OnChange = func(dir, receipt string) { fmt.Fprintf(os.Stderr, "Changed in %q\n%s", dir, receipt) }
	var output string
	var err error
	if len(args) == 3 && args[1] == "--run-held" {
		var raw []byte
		raw, err = io.ReadAll(os.Stdin)
		if err == nil {
			output, err = loader.RunTree(raw, args[2])
		}
	} else {
		output, err = loader.Run(args[1], args[2:]...)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(output)
}

func session() (plan.Session, error) {
	dir, err := os.MkdirTemp("", "skyra-boot-")
	if err != nil {
		return plan.Session{}, err
	}
	model := drive.ClaudeSession{Model: drive.NewClaudeModel(), Dir: dir}
	return plan.Session{Close: func() { os.RemoveAll(dir) }, Ask: func(system, input string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return model.Ask(ctx, system, input)
	}}, nil
}
