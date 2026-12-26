package main

import (
	"bufio"
	"errors"
	"io"
	"sync"
	"sync/atomic"
)

const (
	maxLine    = 4 << 20 // bytes in a line, its newline left out
	maxAnswers = 64      // that wait for somebody who does not read them
)

var errTooLong = errors.New("a line is longer than 4 MiB")

// readLine reads up to a newline, or to the end. Of a longer line than limit it keeps
// nothing, and reads it to its end.
func readLine(r *bufio.Reader, limit int) ([]byte, error) {
	var line []byte
	long := false
	for {
		some, err := r.ReadSlice('\n')
		if err == nil {
			some = some[:len(some)-1]
		}
		if long = long || len(line)+len(some) > limit; long {
			line = nil
		} else {
			line = append(line, some...)
		}
		switch {
		case errors.Is(err, bufio.ErrBufferFull):
			continue
		case long && (err == nil || err == io.EOF):
			return nil, errTooLong
		case err == io.EOF && len(line) > 0, err == nil:
			return line, nil
		}
		return nil, err
	}
}

// Conn is one connection: lines come in and go out. Whoever does not read what goes out
// holds up only what comes in from them.
type Conn struct {
	studio *Studio // or nil, if this is stdin and stdout
	actors map[string]bool

	mu      sync.Mutex
	changed sync.Cond
	waiting [][]byte // what goes out, the first of it perhaps being written now
	ended   bool

	handing atomic.Bool // a line was read and not dealt with yet
}

// newConn writes to w beside everything else, and tells failed if it cannot.
func newConn(w io.Writer, studio *Studio, failed func(error)) *Conn {
	c := &Conn{studio: studio, actors: map[string]bool{}}
	c.changed.L = &c.mu
	go func() {
		for {
			line, ok := c.first()
			if !ok {
				return
			}
			if _, err := w.Write(line); err != nil {
				if c.end() {
					failed(err)
				}
				return
			}
			c.written()
		}
	}()
	return c
}

func (c *Conn) first() (line []byte, ok bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.waiting) == 0 && !c.ended {
		c.changed.Wait()
	}
	if c.ended {
		return nil, false
	}
	return c.waiting[0], true
}

func (c *Conn) written() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ended {
		c.waiting = c.waiting[1:]
	}
	c.changed.Broadcast()
}

// send leaves a line to be written, and never waits for that. After the end it is dropped.
func (c *Conn) send(line []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.ended {
		c.waiting = append(c.waiting, line)
	}
	c.changed.Broadcast()
}

// drained waits until fewer than n lines wait to be written.
func (c *Conn) drained(n int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for len(c.waiting) >= n && !c.ended {
		c.changed.Wait()
	}
}

// end drops what was not written, and says whether this was the first end.
func (c *Conn) end() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	first := !c.ended
	c.ended, c.waiting = true, nil
	c.changed.Broadcast()
	return first
}

// arrival is a line that came in, or the error there was instead.
type arrival struct {
	conn *Conn
	line []byte
	err  error
	done chan struct{} // closed once it was dealt with
}

// receive hands over the lines that come in one at a time, and the error that ends them.
func (c *Conn) receive(r io.Reader, arrivals chan<- arrival) {
	in := bufio.NewReader(r)
	for {
		c.drained(maxAnswers)
		line, err := readLine(in, maxLine)
		a := arrival{c, line, err, make(chan struct{})}
		c.handing.Store(true)
		arrivals <- a
		<-a.done
		c.handing.Store(false)
		if err != nil && err != errTooLong {
			return
		}
	}
}
