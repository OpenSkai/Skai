// Package manual describes executable contracts without granting execution.
package manual

import (
	"encoding/json"
	"fmt"

	"skyra/typesys-prototype/experiment/readonly/spec"
)

type Document struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Inputs      string            `json:"inputs"`
	Output      string            `json:"output"`
	Example     string            `json:"example"`
	Flags       map[string]string `json:"flags,omitempty"`
}

type usage struct{ description, inputs, example string }

var commands = map[string]usage{
	"ls":           {"List a directory. Plain lines retain their directory for reuse.", "[path]", "tools.ls(tools.ls.flags.a)"},
	"cat":          {"Read one file.", "path", "tools.cat(path)"},
	"head":         {"Read the first lines of one file.", "path", "tools.head(path)"},
	"tail":         {"Read the last lines of one file.", "path", "tools.tail(path)"},
	"grep":         {"Search one file for matching lines.", "pattern, path", "tools.grep(tools.grep.flags.n, pattern, path)"},
	"wc":           {"Count lines, words or bytes.", "path", "tools.wc(tools.wc.flags.l, path)"},
	"stat":         {"Inspect mode, size and modification time.", "path", "tools.stat(path)"},
	"file":         {"Identify a file from its contents.", "path", "tools.file(path)"},
	"du":           {"Measure logical size.", "[path]", "tools.du()"},
	"pwd":          {"Show the node working directory.", "none", "tools.pwd()"},
	"write":        {"Create a new file without overwriting an existing file.", "path, text", "tools.write(path, body)"},
	"edit":         {"Replace exactly one occurrence in an existing file.", "path, old, new", "tools.edit(path, old, new)"},
	"mkdir":        {"Create one directory.", "path", "tools.mkdir(path)"},
	"capabilities": {"Discover human grants and available Think extensions.", "none", "tools.capabilities()"},
	"tree":         {"Read project nodes in focus, optionally filtering by name.", "[query]", "t=tools.tree(); inspect(t.nodes,count=5)"},
}

func Lookup(name string) (Document, bool) {
	u, ok := commands[name]
	if !ok {
		return Document{}, false
	}
	cmd, _ := spec.Lookup(name)
	d := Document{name, u.description, u.inputs, "result with exit, stdout, stderr, argv, cwd and origin", u.example, cmd.Flags}
	if name == "tree" {
		d.Output = "project metadata and .nodes with id, name, path, kind, signature, intent, intent_source, revision and missing"
	}
	if name == "capabilities" {
		d.Output = "JSON list in .stdout. Think-only entries cannot be granted to child nodes."
	}
	if len(cmd.Flags) > 0 {
		d.Inputs = "optional tools." + name + ".flags handles first, then " + u.inputs
	}
	return d, true
}
func Help(name string) (string, error) {
	doc, ok := Lookup(name)
	if !ok {
		return "", fmt.Errorf("no documentation for %q", name)
	}
	raw, err := json.Marshal(doc)
	return string(raw), err
}
