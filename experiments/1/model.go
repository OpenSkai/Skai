package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"time"
)

// What never changes.

type HandleAddr string   // h/…
type RelationAddr string // r/…

type Handle struct {
	MadeFrom RelationAddr // empty only for what boot made
	Source   Artifact
}

type Relation struct {
	ID       string // a uuid
	At       time.Time
	Input    HandleAddr
	Function HandleAddr
	Output   HandleAddr // not in the address: it points back here
}

type Artifact struct{ Content any }

func (h Handle) Addr() HandleAddr { return HandleAddr("h/" + hash(h)) }

func (r Relation) Addr() RelationAddr {
	r.Output = ""
	return RelationAddr("r/" + hash(r))
}

// What is now.

type Head struct {
	Drives   HandleAddr // the function. Never changes
	PointsTo HandleAddr // the state. Moves with every step
}

type Core struct {
	UUID         string
	NextRelation Head
}

func hash(v any) string {
	text, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return fmt.Sprintf("%x", sha256.Sum256(text))
}

func newUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	b[6], b[8] = b[6]&0x0f|0x40, b[8]&0x3f|0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[:4], b[4:6], b[6:8], b[8:10], b[10:])
}
