package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"strings"
)

var errWorkerLimit = errors.New("worker frame exceeds limits")
var errWorkerDepth = errors.New("worker output too deep")
var errWorkerSteps = errors.New("too many steps")

// Handles already have canonical text. Charge every occurrence (even
// repeated references), array punctuation and the five-byte header.
func workerFrame(kind byte, hs []*Handle) ([]byte, error) {
	if len(hs) == 0 {
		return nil, errInput
	}
	n := 6
	for _, h := range hs {
		if len(h.text) >= workerFrameLimit-n {
			return nil, errWorkerLimit
		}
		n += len(h.text) + 1
	}
	b := make([]byte, 5, n)
	b[0] = kind
	b = append(b, '[')
	for i, h := range hs {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, h.text...)
	}
	b = append(b, ']')
	if !workerDepthOK(b[5:]) {
		return nil, errWorkerDepth
	}
	binary.BigEndian.PutUint32(b[1:], uint32(len(b)-5))
	return b, nil
}

// Scan raw UTF-8 before decoding allocates any nested structure. decode
// handles the rest of the grammar; delimiters inside strings do not count.
func workerDepthOK(b []byte) bool {
	depth := 0
	quoted := false
	for i := 0; i < len(b); i++ {
		c := b[i]
		if quoted && c == '\\' {
			i++
			continue
		}
		if c == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		switch c {
		case '[', '{':
			depth++
			if depth > workerDepth {
				return false
			}
		case ']', '}':
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0 && !quoted
}

func readWorkerFrame(r io.Reader, kinds string) (byte, []*Handle, error) {
	var header [5]byte
	if _, err := io.ReadFull(r, header[:]); err != nil {
		return 0, nil, err
	}
	k, n := header[0], binary.BigEndian.Uint32(header[1:])
	if strings.IndexByte(kinds, k) < 0 || n > workerFrameLimit-5 {
		return 0, nil, errWorkerLimit
	}
	if n == 0 {
		if k == 'C' || k == 'R' {
			return 0, nil, errInput
		}
		return k, nil, nil
	}
	if k != 'C' && k != 'R' {
		return 0, nil, errInput
	}
	b := make([]byte, n)
	if _, err := io.ReadFull(r, b); err != nil {
		return 0, nil, err
	}
	if !workerDepthOK(b) {
		return 0, nil, errWorkerDepth
	}
	v, err := decode(b)
	if err != nil {
		return 0, nil, err
	}
	items, _ := v.(list)
	if len(items) == 0 {
		return 0, nil, errInput
	}
	var hs []*Handle
	for _, item := range items {
		o, _ := item.(object)
		parts, ok := names(o["parts"])
		if !ok || !has(o, "parts", "value") {
			return 0, nil, errInput
		}
		h, err := newHandle(o["value"], parts...)
		if err != nil {
			return 0, nil, err
		}
		hs = append(hs, h)
	}
	// Reject duplicate keys and any noncanonical encoding.
	canonical, err := workerFrame(k, hs)
	if err != nil || !bytes.Equal(canonical[5:], b) {
		return 0, nil, errInput
	}
	return k, hs, nil
}

func workerReply(r io.Reader) ([]*Handle, string) {
	k, hs, err := readWorkerFrame(r, "RSDL")
	if err != nil {
		return nil, "worker died"
	}
	switch k {
	case 'S':
		return nil, errWorkerSteps.Error()
	case 'D':
		return nil, errWorkerDepth.Error()
	case 'L':
		return nil, "worker output limit"
	}
	return hs, ""
}

// Enter before both main and TestMain, so verification, packaged Studio
// and tests all run exactly the same worker.
func init() {
	if len(os.Args) == 2 && os.Args[1] == "--skai-core-worker" {
		if serveWorker(os.Stdin, os.Stdout) != nil {
			os.Exit(1)
		}
		os.Exit(0)
	}
}

func serveWorker(in io.Reader, out io.Writer) error {
	var programs Programs
	for {
		_, hs, err := readWorkerFrame(in, "C")
		if err == io.EOF {
			return nil
		}
		if err != nil || len(hs) < 2 || len(hs[1].Parts) != len(hs)-2 {
			return errInput
		}
		input := Opened{hs[1], hs[2:]}
		for i, h := range input.parts {
			if h.Name != input.x.Parts[i] {
				return errInput
			}
		}
		made, stop := programs.invoke(hs[0], input)
		var reply []byte
		if stop == nil {
			reply, stop = workerFrame('R', made)
		}
		if stop != nil {
			reply = []byte{'L', 0, 0, 0, 0}
			if stop == errWorkerSteps {
				reply[0] = 'S'
			}
			if stop == errWorkerDepth {
				reply[0] = 'D'
			}
		}
		if _, err := out.Write(reply); err != nil {
			return err
		}
	}
}
