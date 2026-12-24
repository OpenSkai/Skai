// Package first records observations and pure reductions in one local journal.
// The host binds actors, versioned core implementations and effect authority.
package first

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// H is an immutable, self-contained JSON tree. The empty string means absent.
// Identity compares encoded bytes (including numeric spelling), not Go types.
type H string

type node struct {
	Value json.RawMessage `json:"value"`
	Parts []H             `json:"parts,omitempty"`
}

// New requires JSON-encodable values. Go's encoder orders string map keys.
func New(value any, parts ...H) H {
	v, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	b, err := json.Marshal(node{v, parts})
	if err != nil {
		panic(err)
	}
	return H(b)
}

func (h H) ID() string {
	sum := sha256.Sum256([]byte(h))
	return hex.EncodeToString(sum[:])
}

func (h H) Value(dst any) error {
	var v struct{ Value json.RawMessage }
	if err := json.Unmarshal([]byte(h), &v); err != nil {
		return err
	}
	return json.Unmarshal(v.Value, dst)
}

func (h H) Parts() []H {
	var v node
	if err := json.Unmarshal([]byte(h), &v); err != nil {
		return nil
	}
	return v.Parts
}

func (h H) MarshalJSON() ([]byte, error) {
	if h == "" {
		return []byte("null"), nil
	}
	return []byte(h), nil
}

func (h *H) UnmarshalJSON(b []byte) error {
	if string(b) == "null" {
		*h = ""
		return nil
	}
	var v struct{ Value json.RawMessage }
	if json.Unmarshal(b, &v) != nil || len(v.Value) == 0 {
		return errors.New("invalid handle")
	}
	*h = H(b)
	return nil
}

type Cell struct {
	Key   string
	Rev   int
	Data  H
	Owner string
}
type Request struct {
	ID, Actor, Core string
	Frame           int
	Keys            []string
	Body            H
}
type Input struct {
	Actor  string
	Body   H
	Cells  []Cell
	Result H
}
type Output struct {
	Writes  map[string]H
	Reply   H
	Effect  string
	Arg     H
	Failure string
}
type Reply struct {
	Status string
	Data   H
	Seq    int
}
type Core func(H) H
type Effect func(H) H
type Allow func(actor, effect string) bool

// Config is immutable for the lifetime of a Store. A nil Allow denies all effects.
type Config struct {
	Cores   map[string]Core
	Effects map[string]Effect
	Allow   Allow
	Hook    func(string)
}
