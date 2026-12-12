package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"skyra/typesys-prototype/drive"
	think "skyra/typesys-prototype/experiment/78-think"
	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	dir := flag.String("dir", ".", "directory to explore")
	grants := flag.String("exec", readonly.Names, "space-separated executable grants")
	model := drive.NewClaudeModel()
	flag.StringVar(&model.Model, "model", model.Model, "Claude model")
	flag.Parse()
	goal := strings.Join(flag.Args(), " ")
	if goal == "" {
		return fmt.Errorf("usage: think [-dir PATH] GOAL")
	}
	n := node.Node{Goal: goal, Directory: *dir, Executables: strings.Fields(*grants)}
	core, err := think.Boot(n)
	if err != nil {
		return err
	}
	shell, err := readonly.Open(n)
	if err != nil {
		return err
	}
	defer shell.Close()
	root, err := os.MkdirTemp("", "skyra-think-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(root)
	session := drive.ClaudeSession{Model: model, Dir: root}
	ask := func(system, delta string) (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		return session.Ask(ctx, system, delta)
	}
	input := bufio.NewScanner(os.Stdin)
	for line := goal; ; {
		if strings.TrimSpace(line) != "" {
			notices, finish := drive.TerminalNotifications(os.Stderr)
			msg, err := core.TurnWithStatus(line, ask, shell.Exec, notices)
			finish()
			if err != nil {
				return err
			}
			fmt.Println(msg)
		}
		fmt.Fprint(os.Stderr, "> ")
		if !input.Scan() {
			return input.Err()
		}
		line = input.Text()
	}
}
