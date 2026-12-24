// Package skai is the V5 supervisor. It runs a request through a tree of
// program instances and records the whole outcome as one commit. It
// knows how a program is described and nothing about what one means.
package skai

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"unicode/utf8"
)

type Raw = json.RawMessage

type Object map[string]any

func encode(v any) Raw {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}

func denied(reason string) Raw { return encode(Object{"status": "denied", "error": reason}) }
func failed(reason string) Raw { return encode(Object{"status": "failed", "error": reason}) }

// canonical gives equal JSON values equal text: key order and spacing are
// ignored, and numbers compare as binary64, which is what a core sees.
func canonical(raw Raw) (string, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", err
	}
	return string(encode(unsignZero(v))), nil
}

func unsignZero(v any) any {
	switch x := v.(type) {
	case float64:
		if x == 0 {
			return 0.0
		}
	case map[string]any:
		for k, u := range x {
			x[k] = unsignZero(u)
		}
	case []any:
		for i, u := range x {
			x[i] = unsignZero(u)
		}
	}
	return v
}

// Definition says where a value came from. Output is derived from the value,
// so equal values share it without the supervisor keeping a table.
type Definition struct {
	Producer     string   `json:"producer"`
	Dependencies []string `json:"dependencies"`
	Output       string   `json:"output"`
}

type Body struct {
	Handle     string     `json:"handle"`
	Definition Definition `json:"definition"`
	Value      Raw        `json:"value"`
}

func newBody(producer string, dependencies []string, value Raw) Body {
	text, err := canonical(value)
	if err != nil {
		panic(err)
	}
	output := fmt.Sprintf("outputs/%x", sha256.Sum256([]byte(text)))
	return Body{newHandle(), Definition{producer, append([]string{}, dependencies...), output}, value}
}

// Handles are random, not journal positions: a position can be reused after
// unflushed records are lost, and the host may still hold the old handle.
func newHandle() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	b[6] = b[6]&15 | 64
	b[8] = b[8]&63 | 128
	return fmt.Sprintf("handles/%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// fields decodes an object, refusing keys outside allowed. Struct decoding
// would accept unknown keys and match names case-insensitively.
func fields(raw Raw, allowed ...string) (map[string]Raw, error) {
	var m map[string]Raw
	if err := json.Unmarshal(raw, &m); err != nil || m == nil {
		return nil, errors.New("expected an object")
	}
	for key := range m {
		known := false
		for _, a := range allowed {
			known = known || a == key
		}
		if !known {
			return m, fmt.Errorf("unexpected field %q", key)
		}
	}
	return m, nil
}

// member reads one key, or nil if raw is not an object holding it.
func member(raw Raw, key string) Raw {
	var m map[string]Raw
	_ = json.Unmarshal(raw, &m)
	return m[key]
}

func orNull(raw Raw) Raw {
	if raw == nil {
		return Raw("null")
	}
	return raw
}

func viewNames(raw Raw) (names []string, err error) {
	if json.Unmarshal(raw, &names) != nil || names == nil {
		return nil, errors.New("a view is a list of instance names")
	}
	return names, nil
}

func text(raw Raw) string {
	var v any
	_ = json.Unmarshal(raw, &v)
	s, _ := v.(string)
	return s
}

var uuidPattern = regexp.MustCompile(`^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`)

// parse returns whatever id and op it could read, even with an error, so that
// a bad line can still be answered.
func parse(line []byte) (id, op string, args Raw, err error) {
	m, err := fields(line, "id", "op", "args")
	if id = text(m["id"]); !uuidPattern.MatchString(id) {
		return "", "", nil, errors.New("no usable id")
	}
	op, args = text(m["op"]), orNull(m["args"])
	if err != nil {
		return id, op, args, err
	}
	if op == "" {
		return id, op, args, errors.New("missing op")
	}
	if !utf8.Valid(line) {
		return id, op, args, errors.New("not UTF-8")
	}
	if _, err = canonical(args); err != nil {
		return id, op, args, errors.New("unusable args")
	}
	return id, op, args, nil
}
