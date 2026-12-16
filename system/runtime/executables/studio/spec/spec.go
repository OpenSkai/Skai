// Package spec describes Studio's read-only executables. The prompt, bindings
// and driver all consult the same flag declarations.
package spec

import "maps"

type Executable struct {
	Name  string
	Flags map[string]string // Starlark attribute -> meaning of the single-letter switch
}

var commands = []Executable{
	{"ls", map[string]string{"a": "include hidden entries", "l": "show mode, size and date before each name", "h": "human-readable sizes in long listings"}},
	{"cat", map[string]string{"n": "number lines"}},
	{"head", nil},
	{"tail", nil},
	{"grep", map[string]string{"i": "ignore case", "n": "show line numbers", "v": "select nonmatching lines", "c": "count selected lines", "F": "match fixed strings"}},
	{"wc", map[string]string{"l": "count lines", "w": "count words", "c": "count bytes"}},
	{"stat", nil},
	{"file", map[string]string{"b": "omit input label"}},
	{"du", map[string]string{"h": "human-readable size"}},
	{"pwd", nil},
}

func Names() []string {
	names := make([]string, len(commands))
	for i, c := range commands {
		names[i] = c.Name
	}
	return names
}

func Lookup(name string) (Executable, bool) {
	for _, c := range commands {
		if c.Name == name {
			c.Flags = maps.Clone(c.Flags)
			return c, true
		}
	}
	return Executable{}, false
}
