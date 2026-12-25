package main

import (
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"

	"skai3/cmd/launcher"
)

// Set only in the signed application bundle.
var diagnosticPath string
var packagedWarning func() func()

func studioMain(args []string) int {
	if diagnosticPath != "" {
		out, err := os.OpenFile(diagnosticPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
		if err != nil {
			log.Print(err)
			return 1
		}
		defer out.Close()
		log.SetOutput(out)
		os.Stderr = out
	} else {
		args = args[1:]
	}
	log.SetPrefix(fmt.Sprintf("supervisor=%d ", os.Getpid()))
	code, err := runStudio(args)
	if err != nil {
		log.Print(err)
		code = 1
	}
	log.Printf("supervisor_exit=%d", code)
	return code
}

func runStudio(args []string) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 1, err
	}
	flags := flag.NewFlagSet("studio", flag.ContinueOnError)
	path := flags.String("log", "", "v2 drawing")
	studio := flags.String("studio", filepath.Join(filepath.Dir(exe), "Studio"), "Studio executable")
	core := flags.String("core", "canvas", "session core")
	cores := flags.String("cores", "", "additional core directory")
	grants := flags.String("grants", "", "v2 grants and command bindings")
	actor := flags.String("actor", "local", "actor")
	if err := flags.Parse(args); err != nil {
		return 1, err
	}
	if flags.NArg() != 0 || (*path == "" && diagnosticPath == "") {
		return 1, errors.New("usage: skai3 studio -log FILE [-studio PATH] [-actor NAME] [-core NAME] [-cores DIR] [-grants FILE]")
	}
	if *path == "" {
		if os.Getenv("SKAI_STUDIO_TEST") != "" {
			*path = filepath.Join(filepath.Dir(diagnosticPath), "test-v2.log")
		} else {
			config, err := os.UserConfigDir()
			if err != nil {
				return 1, err
			}
			dir := filepath.Join(config, "Skai Studio", "Skai3")
			if err := os.MkdirAll(dir, 0700); err != nil {
				return 1, err
			}
			*path = filepath.Join(dir, "canvas-v2.log")
		}
	}
	if *grants == "" && (*actor != "local" || *core != "canvas") {
		return 1, errors.New("supply -grants for a non-default actor or core")
	}
	engine, err := NewConfiguredEngine(*path, *actor, *core, *cores, *grants)
	if err != nil {
		return 1, err
	}
	var show func() func()
	if diagnosticPath != "" && os.Getenv("SKAI_STUDIO_TEST") == "" {
		show = packagedWarning
	}
	code, err := launcher.RunWithWarning(engine, *studio, show)
	return code, errors.Join(err, engine.Close())
}
