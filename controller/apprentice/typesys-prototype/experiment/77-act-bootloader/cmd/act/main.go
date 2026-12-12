// Command act runs a single supplied Starlark program against read-only grants.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"os"
	"strings"

	"skyra/typesys-prototype/drive"
	boot "skyra/typesys-prototype/experiment/77-act-bootloader"
	"skyra/typesys-prototype/experiment/readonly"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("usage: act NODE.json PROGRAM.star")
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	var n boot.Node
	decoder := json.NewDecoder(strings.NewReader(string(data)))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&n); err != nil {
		log.Fatal(err)
	}
	source, err := os.ReadFile(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	shell, err := readonly.Open(n)
	if err != nil {
		log.Fatal(err)
	}
	defer shell.Close()
	notices, finish := drive.TerminalNotifications(os.Stderr)
	r := boot.Boot(n).RunWithStatus(string(source), shell.Exec, notices)
	finish()
	if err = json.NewEncoder(os.Stdout).Encode(r); err != nil {
		log.Fatal(err)
	}
	if r.End.Kind == "refused" {
		fmt.Fprintln(os.Stderr, r.End.Refusal)
		os.Exit(1)
	}
}
