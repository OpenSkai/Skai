// Command skyra-act runs one act program for a driver, speaking
// line-delimited JSON on stdin and stdout (docs/proposals/agentic-programs.md,
// Runtime). It computes and asks; it never runs a tool. The driver checks
// every step and runs every act.
//
// The driver sends the frame and the program:
//
//	{"held": {"1": ...}, "next": 2, "tools": {"ls": "$1[2].name"}, "program": "..."}
//
// For each tool call, skyra-act sends the step it stands for and its argv,
// and waits:
//
//	{"act": {"step": "$2 := $1[2].name\n...\nfinal: act: $2 $3", "argv": ["ls", "/t/m"]}}
//
// The driver answers with what arrived, or a refusal by code:
//
//	{"arrival": {"exit": 0, "stdout": "...", "stderr": ""}}
//	{"refused": {"code": "unread", "why": "..."}}
//
// A delegate frame's program delegates instead: skyra-act sends the
// delegation step, and the driver runs the child to its end and answers with
// the child's return as the arrival, or a refusal:
//
//	{"delegate": {"step": "$2 := $1[1]\n$3 := $1[3]\nfinal: delegate: $2 $3"}}
//
// Last, skyra-act sends how the program ended, and exits:
//
//	{"end": {"kind": "done", "final": "...", "steps": [...], "calls": 3, "next": 16, ...}}
//
// kind is done, give-up, continue (it fell off the end) or refused, with
// code, why and the program's line. With -doc, skyra-act reads a frame and
// prints the prompt's library section for it instead.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"skyra/typesys-prototype/act"
)

type request struct {
	Kind    string            `json:"kind"`
	Held    map[string]any    `json:"held"`
	Next    int               `json:"next"`
	Tools   map[string]string `json:"tools"`
	Program string            `json:"program"`
}

type answer struct {
	Arrival map[string]any `json:"arrival"`
	Refused *act.Refusal   `json:"refused"`
}

type end struct {
	Kind          string   `json:"kind"`
	Final         string   `json:"final,omitempty"`
	Code          string   `json:"code,omitempty"`
	Why           string   `json:"why,omitempty"`
	Line          int      `json:"line,omitempty"`
	Steps         []string `json:"steps"`
	Calls         int      `json:"calls"`
	Next          int      `json:"next"`
	Version       string   `json:"version"`
	ProgramSHA256 string   `json:"program_sha256"`
}

// pipe is the driver, on the other end of stdin and stdout.
type pipe struct {
	in  *json.Decoder
	out *json.Encoder
}

func (p *pipe) Act(step string, argv []string) (map[string]any, error) {
	return p.ask(map[string]any{"act": map[string]any{"step": step, "argv": argv}})
}

func (p *pipe) Delegate(step string) (map[string]any, error) {
	return p.ask(map[string]any{"delegate": map[string]any{"step": step}})
}

func (p *pipe) ask(m map[string]any) (map[string]any, error) {
	if err := p.out.Encode(m); err != nil {
		return nil, err
	}
	var a answer
	if err := p.in.Decode(&a); err != nil {
		return nil, fmt.Errorf("driver: %w", err)
	}
	if a.Refused != nil {
		return nil, a.Refused
	}
	if a.Arrival == nil {
		return nil, errors.New("driver: an answer is an arrival or a refusal")
	}
	return a.Arrival, nil
}

func frame(r request) (*act.Frame, error) {
	held := make(map[int]any, len(r.Held))
	for k, v := range r.Held {
		n, err := strconv.Atoi(k)
		if err != nil {
			return nil, fmt.Errorf("held: %q is not a level", k)
		}
		held[n] = v
	}
	if _, ok := held[1]; !ok {
		return nil, errors.New("held: a frame holds $1, what it received")
	}
	if r.Kind != "" && r.Kind != "act" && r.Kind != "delegate" {
		return nil, fmt.Errorf("kind: %q is act or delegate", r.Kind)
	}
	return &act.Frame{Kind: r.Kind, Held: held, Next: r.Next, Tools: r.Tools}, nil
}

func run(stdin io.Reader, stdout io.Writer, doc bool) error {
	in := json.NewDecoder(stdin)
	in.UseNumber() // an exit status stays as written: 0, not 0.0
	var r request
	if err := in.Decode(&r); err != nil {
		return fmt.Errorf("request: %w", err)
	}
	f, err := frame(r)
	if err != nil {
		return err
	}
	if doc {
		_, err := io.WriteString(stdout, act.Doc(f))
		return err
	}
	out := json.NewEncoder(stdout)
	e := act.Run(f, r.Program, &pipe{in, out})
	sum := sha256.Sum256([]byte(r.Program))
	res := end{Kind: e.Kind, Final: e.Final, Line: e.Line, Steps: e.Steps, Calls: e.Calls,
		Next: f.Next, Version: act.Version, ProgramSHA256: hex.EncodeToString(sum[:])}
	if res.Steps == nil {
		res.Steps = []string{}
	}
	if e.Refusal != nil {
		res.Code, res.Why = e.Refusal.Code, e.Refusal.Why
	}
	return out.Encode(map[string]any{"end": res})
}

func main() {
	doc := flag.Bool("doc", false, "print the prompt's library section for the frame on stdin")
	flag.Parse()
	if err := run(os.Stdin, os.Stdout, *doc); err != nil {
		fmt.Fprintln(os.Stderr, "skyra-act:", err)
		os.Exit(2)
	}
}
