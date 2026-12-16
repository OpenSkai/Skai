package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"skyra/system/host/studio"
	plan "skyra/typesys-prototype/experiment/80-plan-from-spec"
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
	// The Human column arrives as --allow=ls,cat,... Explicitly empty
	// means none. Without it a tree gets only the read-only commands.
	human := studio.Readers()
	args := os.Args
	if len(args) > 1 && strings.HasPrefix(args[1], "--allow=") {
		human = nil
		if names := strings.TrimPrefix(args[1], "--allow="); names != "" {
			human = strings.Split(names, ",")
		}
		if _, err := studio.Commands(human); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		args = args[1:]
	}
	if len(args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: skyra-boot plan path/to/spec.md | skyra-boot path/to/tree.yaml")
		os.Exit(2)
	}

	var raw []byte
	var dir string
	var err error
	planning := args[1] == "plan"
	switch {
	case len(args) == 3 && args[1] == "--run-held":
		dir = args[2]
		raw, err = io.ReadAll(os.Stdin)
	case planning && len(args) == 3 && filepath.Base(args[2]) == "spec.md":
		dir = filepath.Dir(args[2])
		var root *os.Root
		root, err = os.OpenRoot(dir)
		if err == nil {
			raw, err = root.ReadFile("spec.md")
			root.Close()
		}
	case !planning && len(args) == 2:
		dir = filepath.Dir(args[1])
		raw, err = os.ReadFile(args[1])
	default:
		err = fmt.Errorf("expected spec.md or YAML tree")
	}
	var output string
	if err == nil {
		output, err = studio.RunTree(context.Background(), raw, dir, human, planning, os.Stderr)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Println(output)
}
