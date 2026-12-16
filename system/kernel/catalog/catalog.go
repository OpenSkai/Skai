// Package catalog defines built-in programs independently of project data.
package catalog

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed catalog.go
var source string
var Digest = fmt.Sprintf("%x", sha256.Sum256([]byte(source)))

type FrameChange string

const (
	SetsDirectory        FrameChange = "directory"
	AdvancesConversation FrameChange = "conversation"
)

type Recovery string

const (
	Repeat     Recovery = "repeat"
	Witness    Recovery = "witness"
	Unknowable Recovery = "unknown"
)

type Executable struct {
	Change   FrameChange
	Recovery Recovery
	Kind     string
	Mutates  bool
}

func Composite(name string) bool {
	switch name {
	case "conversion.reconstruct", "conversion.challenge", "conversion.draft_reconstruct", "conversion.draft_challenge", "conversion.verify", "conversion.draft_verify", "conversion.build", "plan.reconstruct", "plan.verify", "plan.build", "plan.apply":
		return true
	}
	return false
}

func Definition(name string) Executable {
	d := Executable{Recovery: Unknowable}
	switch name {
	case "cd":
		d.Change = SetsDirectory
		d.Recovery = Repeat
	case "model":
		d.Change = AdvancesConversation
		d.Kind = "model"
		d.Recovery = Repeat
	case "write", "mkdir", "edit", "apply":
		d.Recovery = Witness
	case "read", "cat", "stat", "du", "ls", "head", "tail", "file", "grep", "wc", "tree", "help":
		d.Recovery = Repeat
	case "judge":
		d.Kind = "model"
		d.Recovery = Repeat
	default:
		if !Composite(name) {
			d.Kind = "exec"
		}
	}
	return d
}

// Replacement computes the expected bytes for the standalone runtime's
// whole-file and unique-match edits. Other request dialects use a probe.
func Replacement(name, value, before string) (string, bool) {
	switch name {
	case "apply":
		return value, true
	case "edit":
		var edit struct{ Old, New string }
		if json.Unmarshal([]byte(value), &edit) == nil && edit.Old != "" && strings.Index(before, edit.Old) >= 0 && strings.Index(before, edit.Old) == strings.LastIndex(before, edit.Old) {
			return strings.Replace(before, edit.Old, edit.New, 1), true
		}
	}
	return "", false
}
