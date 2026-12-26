package main

import (
	"crypto/sha256"
	"fmt"
)

// Handle is a value and references to other handles. It never changes.
type Handle struct {
	Name  string // worked out from the rest
	Value any
	Parts []string
	text  raw // its canonical JSON
}

func newHandle(value any, parts ...string) (*Handle, error) {
	text, err := encode(object{"value": value, "parts": texts(parts)})
	if err != nil {
		return nil, err
	}
	return &Handle{fmt.Sprintf("h/%x", sha256.Sum256(text)), value, parts, text}, nil
}

// handle is for values the supervisor itself made, which always have a canonical form.
func handle(value any, parts ...string) *Handle {
	h, err := newHandle(value, parts...)
	if err != nil {
		panic(err)
	}
	return h
}

// field is one entry of a value that is an object, else nil. Of no handle it is nil too.
func (h *Handle) field(key string) any {
	if h == nil {
		return nil
	}
	o, _ := h.Value.(object)
	return o[key]
}

func (h *Handle) str(key string) string {
	s, _ := h.field(key).(string)
	return s
}

var nothing = handle(nil)

func actor(name string) *Handle      { return handle(object{"actor": name}) }
func page(actor string) *Handle      { return handle(object{"page": actor}) }
func firstState(core string) *Handle { return handle(object{"state": core}) }

func coreHandle(name, source string) (*Handle, error) {
	return newHandle(object{"core": name, "source": source})
}

func commandHandle(name string, command []string) (*Handle, error) {
	return newHandle(object{"command": texts(command), "name": name})
}

func studioHandle(command []string) (*Handle, error) {
	return newHandle(object{"studio": texts(command)})
}

// The supervisor's own operations are functions too.
var (
	look      = handle(object{"supervisor": "look"})
	read      = handle(object{"supervisor": "read"})
	seen      = handle(object{"supervisor": "seen"})
	change    = handle(object{"supervisor": "change"})
	put       = handle(object{"supervisor": "put"})
	authority = handle(object{"supervisor": "authority"})
	session   = handle(object{"supervisor": "session"})
	boot      = handle(object{"supervisor": "boot"})
	watch     = handle(object{"supervisor": "watch"})
	terminate = handle(object{"supervisor": "terminate"})
)

// kind says what sort of function acted. Only the f of a crossing is ever asked.
func kind(f *Handle) string {
	if f == nil { // a crossing that only says what came out
		return ""
	}
	for _, k := range []string{"actor", "core", "command", "studio", "page"} {
		if f.field(k) != nil {
			return k
		}
	}
	return f.str("supervisor")
}

func failed(why string) *Handle { return handle(object{"failed": why}) }

// contents collects parts in order of first use, each once.
type contents struct {
	names []string
	at    map[string]int
}

func (c *contents) index(name string) any {
	if name == "" {
		return nil
	}
	i, ok := c.at[name]
	if !ok {
		if c.at == nil {
			c.at = map[string]int{}
		}
		i = len(c.names)
		c.at[name] = i
		c.names = append(c.names, name)
	}
	return num(i)
}
