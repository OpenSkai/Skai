package main

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

//go:embed cores/*.star
var builtIn embed.FS

// grant is what an actor may use: a command by its name, or the places of a core.
type grant struct{ actor, name string }

// Configuration is what was read at a start. The core that a name stands for, and what an
// actor may do, follow from the latest one in the log.
type Configuration struct {
	*Handle
	log      string // the log's identity
	actor    string // who Studio is for
	studio   string // its handle, or ""
	cores    map[string]string
	commands map[grant]string
	edits    map[grant]bool
}

// settings are what the command line says, as handles.
type settings struct {
	cores    map[string]*Handle
	commands []granted
	edits    []grant
	studio   *Handle // or nil
	actor    string
}

type granted struct {
	actor   string
	command *Handle
}

// configuration is the handle for these settings, after its parts: the cores, the commands and Studio.
func (s settings) configuration(log string) []*Handle {
	var made []*Handle
	parts := contents{}
	index := func(h *Handle) any {
		made = append(made, h)
		return parts.index(h.Name)
	}
	cores, commands, edits := object{}, list{}, list{}
	for _, name := range keys(s.cores) {
		cores[name] = index(s.cores[name])
	}
	for _, g := range s.commands {
		commands = append(commands, list{g.actor, index(g.command)})
	}
	for _, g := range s.edits {
		edits = append(edits, list{g.actor, g.name})
	}
	var studio any
	if s.studio != nil {
		studio = index(s.studio)
	}
	return append(made, handle(object{"log": log, "cores": cores, "commands": commands, "edits": edits,
		"studio": studio, "actor": s.actor}, parts.names...))
}

// configuration reads what a boot put out.
func (l *Log) configuration(h *Handle) (*Configuration, error) {
	wrong := errors.New("this is not a configuration")
	v, _ := h.Value.(object)
	cores, isCores := v["cores"].(object)
	commands, isCommands := v["commands"].(list)
	edits, isEdits := v["edits"].(list)
	c := &Configuration{Handle: h, log: h.str("log"), actor: h.str("actor"),
		cores: map[string]string{}, commands: map[grant]string{}, edits: map[grant]bool{}}
	if !has(v, "log", "cores", "commands", "edits", "studio", "actor") || !isCores || !isCommands || !isEdits ||
		!isIdentity(c.log) || !isActor(c.actor) {
		return nil, wrong
	}
	for name, index := range cores {
		core, ok := part(h, index)
		if !ok || core == "" || l.handles[core].str("core") != name || kind(l.handles[core]) != "core" {
			return nil, wrong
		}
		c.cores[name] = core
	}
	for _, row := range commands {
		pair, _ := row.(list)
		if len(pair) != 2 {
			return nil, wrong
		}
		by, isText := pair[0].(string)
		command, ok := part(h, pair[1])
		if !ok || !isText || command == "" || kind(l.handles[command]) != "command" {
			return nil, wrong
		}
		c.commands[grant{by, l.handles[command].str("name")}] = command
	}
	for _, row := range edits {
		pair, ok := names(row)
		if !ok || len(pair) != 2 {
			return nil, wrong
		}
		c.edits[grant{pair[0], pair[1]}] = true
	}
	var ok bool
	if c.studio, ok = part(h, v["studio"]); !ok || c.studio != "" && kind(l.handles[c.studio]) != "studio" {
		return nil, wrong
	}
	return c, nil
}

func isIdentity(s string) bool {
	return len(s) == 32 && strings.Trim(s, "0123456789abcdef") == ""
}

func isActor(s string) bool { return length(s) >= 1 && length(s) <= 100 }
func isID(s string) bool    { return length(s) >= 1 && length(s) <= 200 }

// readGrants reads which commands each actor may have run, and whose places it may change.
func (s *settings) readGrants(path string) error {
	if path == "" {
		return nil
	}
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var rows []struct {
		Actor   string
		Name    *string
		Command []string
		Edit    *string
	}
	d := json.NewDecoder(bytes.NewReader(text))
	d.DisallowUnknownFields()
	if err := d.Decode(&rows); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("%s: more than one JSON value", path)
	}
	named := map[grant]bool{}
	for i, row := range rows {
		wrong := fmt.Errorf("%s: row %d cannot be granted to %q", path, i+1, row.Actor)
		if !isActor(row.Actor) {
			return wrong
		}
		if row.Edit != nil {
			if *row.Edit == "" || row.Name != nil || row.Command != nil {
				return wrong
			}
			s.edits = append(s.edits, grant{row.Actor, *row.Edit})
			continue
		}
		if row.Name == nil || *row.Name == "" || len(row.Command) == 0 {
			return wrong
		}
		g := grant{row.Actor, *row.Name}
		if operations[g.name] || named[g] {
			return wrong
		}
		named[g] = true
		command, err := commandHandle(g.name, row.Command)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		s.commands = append(s.commands, granted{g.actor, command})
	}
	return nil
}

// operations are what a core asks of the supervisor itself. No command can be called that.
var operations = map[string]bool{"read": true, "seen": true, "change": true}

// readCores gives every core's handle by name. Those in dir replace those built in.
func readCores(dir string) (map[string]*Handle, error) {
	cores := map[string]*Handle{}
	add := func(path string, source []byte) (err error) {
		name := strings.TrimSuffix(filepath.Base(path), ".star")
		if cores[name], err = coreHandle(name, string(source)); err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		return nil
	}
	files, err := builtIn.ReadDir("cores")
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		source, err := builtIn.ReadFile("cores/" + f.Name())
		if err != nil {
			return nil, err
		}
		if err := add(f.Name(), source); err != nil {
			return nil, err
		}
	}
	if dir == "" {
		return cores, nil
	}
	given, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	for _, f := range given {
		if filepath.Ext(f.Name()) != ".star" {
			continue
		}
		path := filepath.Join(dir, f.Name())
		source, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if err := add(path, source); err != nil {
			return nil, err
		}
	}
	return cores, nil
}
