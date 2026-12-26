package main

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
)

const header = "skai3-log-v2\n"

// Crossing is one time a function was given an input, and what came out: R(f, x, z).
// It has one of three forms, and what a form lacks is zero here.
type Crossing struct {
	N       int
	F, X, Z string // no Z: it was about to be run
	After   int    // the crossing it follows from
	Of      int    // the started crossing that Z came out of. Then there is no F or X
	ID      string // the request id of an act

	Session  string // the connection it came from or went to
	Delivery int    // the view that a report or an act names
	Base     int    // the view that a view continues
}

// Entry is what one line of the log holds: all of an action, all of it up to or after a
// command, or one other thing. Reports go before that, and views that it gives rise to after.
type Entry struct {
	Seq       int
	Handles   []*Handle // not recorded before, parts first
	Crossings []Crossing
}

// breach is what is wrong with one crossing of a log, found while an entry is read.
type breach struct {
	n   int // where it stands, whatever it says of that itself
	why string
}

func (b *breach) Error() string { return fmt.Sprintf("crossing %d: %s", b.n, b.why) }

func (c Crossing) json() object {
	o := object{"n": num(c.N)}
	for key, text := range map[string]string{"f": c.F, "x": c.X, "z": c.Z, "id": c.ID, "session": c.Session} {
		if text != "" {
			o[key] = text
		}
	}
	for key, n := range map[string]int{"after": c.After, "of": c.Of, "delivery": c.Delivery, "base": c.Base} {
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

// readEntry reads a line whose first crossing is to be n. Written again it must be the same line,
// so nothing in it went unread.
func readEntry(line []byte, n int) (*Entry, error) {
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
	for i, v := range crossings {
		o, _ := v.(object)
		var c Crossing
		c.N, _ = whole(o["n"])
		c.After, _ = whole(o["after"])
		c.Of, _ = whole(o["of"])
		c.F, _ = o["f"].(string)
		c.X, _ = o["x"].(string)
		c.Z, _ = o["z"].(string)
		c.ID, _ = o["id"].(string)
		c.Session, _ = o["session"].(string)
		c.Delivery, _ = whole(o["delivery"])
		c.Base, _ = whole(o["base"])
		ran := c.F != "" && c.X != "" && c.Z != "" && c.Of == 0
		started := c == Crossing{N: c.N, F: c.F, X: c.X, After: c.After, Session: c.Session} && c.F != "" && c.X != ""
		came := c == Crossing{N: c.N, Of: c.Of, Z: c.Z} && c.Of != 0 && c.Z != ""
		if !ran && !started && !came {
			return nil, &breach{n + i, "it has none of the three forms"}
		}
		if c.N != n+i {
			return nil, &breach{n + i, fmt.Sprintf("it says that it is %d", c.N)}
		}
		said, err := encode(v)
		if read, _ := encode(c.json()); err != nil || !bytes.Equal(said, read) {
			return nil, &breach{n + i, "it says something that no crossing does"}
		}
		e.Crossings = append(e.Crossings, c)
	}
	if len(e.Crossings) == 0 || !bytes.Equal(e.line(), line) {
		return nil, errors.New("it is not an entry in canonical form")
	}
	return e, nil
}

// uses is the first crossing of an entry that has to do with a handle: that names it, or one
// recorded here that is made of it. If none does it is the first of all.
func (e *Entry) uses(name string) int {
	with := map[string]bool{name: true}
	for _, other := range e.Handles {
		for _, part := range other.Parts {
			with[other.Name] = with[other.Name] || with[part]
		}
	}
	for _, c := range e.Crossings {
		if with[c.F] || with[c.X] || with[c.Z] {
			return c.N
		}
	}
	return e.Crossings[0].N
}

// scan gives every entry of a log to each, and returns how much of data is whole.
// Only a last line without its newline may be anything else.
func scan(data []byte, each func(*Entry) error) (kept int, err error) {
	n := 1 // the next crossing
	for seq := 0; ; seq++ {
		end := bytes.IndexByte(data[kept:], '\n') + 1
		if end == 0 {
			break
		}
		line := data[kept : kept+end]
		if seq == 0 {
			if string(line) == "skai3-log-v1\n" {
				return 0, errors.New("a log of version 1, which skai3-v1 reads")
			}
			if string(line) != header {
				return 0, errors.New("not a skai3-log-v2")
			}
		} else {
			e, err := readEntry(line, n)
			if err == nil && e.Seq != seq {
				err = fmt.Errorf("it says it is %d", e.Seq)
			}
			if err == nil {
				err = each(e)
			}
			if err != nil {
				return 0, fmt.Errorf("entry %d: %w", seq, err)
			}
			n += len(e.Crossings)
		}
		kept += end
	}
	if kept == 0 && !bytes.HasPrefix([]byte(header), data) {
		return 0, errors.New("not a skai3-log-v2") // and not ours to cut
	}
	return kept, nil
}
