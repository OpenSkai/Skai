package main

import (
	"bytes"
	"errors"
	"os/exec"
)

// runCommand runs a command once, and makes a handle of whatever can be known of it.
func runCommand(f, request *Handle) *Handle {
	argv, _ := names(f.field("command"))
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Env = unsupervised()
	var stdout, stderr bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(request.text), &stdout, &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil || !cmd.ProcessState.Exited() {
		if err == nil {
			err = errors.New("it did not exit")
		}
		return handle(object{"unrun": clean(err.Error())})
	}
	value := object{"exit": num(cmd.ProcessState.ExitCode()), "stderr": clean(stderr.String())}
	if output, err := decode(stdout.Bytes()); err == nil {
		value["output"] = output
		if h, err := newHandle(value); err == nil {
			return h
		}
	}
	value["output"] = clean(stdout.String())
	return handle(value)
}
