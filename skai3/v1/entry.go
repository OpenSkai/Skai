package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
)

const header = "skai3-log-v1\n"

// Crossing is one time a function was given an input, and what came out: R(f, x, z).
// It has one of three forms, and what a form lacks is zero here.
type Crossing struct {
	N       int
	F, X, Z string // no Z: it was about to be run
	After   int    // the crossing it follows from
	Of      int    // the started crossing that Z came out of. Then there is no F or X
	ID      string // the request id of an act
}

// Entry is what one line of the log holds: all of an action, or all of it up to or after a command.
type Entry struct {
	Seq       int
	Handles   []*Handle // not recorded before, parts first
	Crossings []Crossing
}

func (c Crossing) json() object {
	o := object{"n": num(c.N)}
	for key, text := range map[string]string{"f": c.F, "x": c.X, "z": c.Z, "id": c.ID} {
		if text != "" {
			o[key] = text
		}
	}
	for key, n := range map[string]int{"after": c.After, "of": c.Of} {
		if n != 0 {
			o[key] = num(n)
		}
	}
	return o
}

func (e *Entry) line() []byte {
	handles, crossings := list{}, list{}
	for _, h := range e.Handles {
		handles = append(handles, h.text)
	}
	for _, c := range e.Crossings {
		crossings = append(crossings, c.json())
	}
	body, err := encode(object{"seq": num(e.Seq), "handles": handles, "crossings": crossings})
	if err != nil {
		panic(err) // every part of it was encoded before
	}
	return fmt.Appendf(nil, "%x %s\n", sha256.Sum256(body), body)
}

// readEntry reads a line. Written again it must be the same line, so nothing in it went unread.
func readEntry(line []byte) (*Entry, error) {
	if len(line) < 66 || line[64] != ' ' || string(line[:64]) != fmt.Sprintf("%x", sha256.Sum256(line[65:len(line)-1])) {
		return nil, errors.New("its checksum is wrong")
	}
	v, err := decode(line[65:])
	if err != nil {
		return nil, err
	}
	body, _ := v.(object)
	e := &Entry{}
	e.Seq, _ = whole(body["seq"])
	handles, _ := body["handles"].(list)
	for _, v := range handles {
		o, _ := v.(object)
		parts, _ := names(o["parts"])
		h, err := newHandle(o["value"], parts...)
		if err != nil {
			return nil, err
		}
		e.Handles = append(e.Handles, h)
	}
	crossings, _ := body["crossings"].(list)
	for _, v := range crossings {
		o, _ := v.(object)
		var c Crossing
		c.N, _ = whole(o["n"])
		c.After, _ = whole(o["after"])
		c.Of, _ = whole(o["of"])
		c.F, _ = o["f"].(string)
		c.X, _ = o["x"].(string)
		c.Z, _ = o["z"].(string)
		c.ID, _ = o["id"].(string)
		run := c.F != "" && c.X != "" && c.Of == 0 && (c.Z != "" || c.After != 0)
		came := c.F == "" && c.X == "" && c.Of != 0 && c.Z != "" && c.After == 0 && c.ID == ""
		if !run && !came {
			return nil, errors.New("a crossing has none of the three forms")
		}
		e.Crossings = append(e.Crossings, c)
	}
	if len(e.Crossings) == 0 || !bytes.Equal(e.line(), line) {
		return nil, errors.New("it is not an entry in canonical form")
	}
	return e, nil
}

// scan gives every entry of a log to each, and returns how much of data is whole.
// Only a last line without its newline may be anything else.
func scan(data []byte, each func(*Entry) error) (kept int, err error) {
	for seq := 0; ; seq++ {
		end := bytes.IndexByte(data[kept:], '\n') + 1
		if end == 0 {
			break
		}
		line := data[kept : kept+end]
		if seq == 0 {
			if string(line) != header {
				return 0, errors.New("not a skai3-log-v1")
			}
		} else {
			e, err := readEntry(line)
			if err == nil && e.Seq != seq {
				err = fmt.Errorf("it says it is %d", e.Seq)
			}
			if err == nil {
				err = each(e)
			}
			if err != nil {
				return 0, fmt.Errorf("entry %d: %w", seq, err)
			}
		}
		kept += end
	}
	if kept == 0 && !bytes.HasPrefix([]byte(header), data) {
		return 0, errors.New("not a skai3-log-v1") // and not ours to cut
	}
	return kept, nil
}
