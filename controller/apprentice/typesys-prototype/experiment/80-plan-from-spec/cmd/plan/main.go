package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"skyra/typesys-prototype/drive"
	plan "skyra/typesys-prototype/experiment/80-plan-from-spec"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
func run() error {
	check := flag.Bool("check", false, "validate a tree and boot its root without running it")
	flag.Parse()
	if flag.NArg() != 1 {
		return fmt.Errorf("usage: plan path/to/spec.md | plan -check tree.yaml")
	}
	path := flag.Arg(0)
	if *check {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		t, err := plan.Load(data)
		if err != nil {
			return err
		}
		r, err := plan.Boot(t)
		if err != nil {
			return err
		}
		fmt.Printf("Validated tree. Booted %s with SHA-256 %s\n", t.Image, r.ImageSHA256())
		return nil
	}
	if filepath.Base(path) != "spec.md" {
		return fmt.Errorf("expected path to spec.md")
	}
	t, _, err := plan.Generate(filepath.Dir(path), claude)
	if err != nil {
		return err
	}
	data, err := t.YAML()
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(data)
	return err
}

func claude(markdown string) (string, error) {
	dir, err := os.MkdirTemp("", "skyra-plan-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	session := drive.ClaudeSession{Model: drive.NewClaudeModel(), Dir: dir}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return session.Ask(ctx, plan.Prompt(), markdown)
}
