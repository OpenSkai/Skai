package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

type grant struct{ actor, name string }

// readGrants reads which commands each actor may have run.
func readGrants(path string) (map[grant]*Handle, error) {
	grants := map[grant]*Handle{}
	if path == "" {
		return grants, nil
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rows []struct {
		Actor, Name string
		Command     []string
	}
	d := json.NewDecoder(bytes.NewReader(text))
	d.DisallowUnknownFields()
	if err := d.Decode(&rows); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return nil, fmt.Errorf("%s: more than one JSON value", path)
	}
	for _, row := range rows {
		g := grant{row.Actor, row.Name}
		if row.Actor == "" || row.Name == "" || len(row.Command) == 0 || row.Name == "read" || row.Name == "change" || grants[g] != nil {
			return nil, fmt.Errorf("%s: %q cannot be granted %q", path, row.Actor, row.Name)
		}
		if grants[g], err = commandHandle(row.Name, row.Command); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return grants, nil
}

// runCommand runs a command once, and makes a handle of whatever can be known of it.
func runCommand(f, request *Handle) *Handle {
	argv, _ := names(f.field("command"))
	cmd := exec.Command(argv[0], argv[1:]...)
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
