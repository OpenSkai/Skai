package process

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
)

// Log is an immutable, append-only list. Appending shares the earlier
// entries, so every run state that holds a log sees exactly the entries it
// counted, and a step copies nothing. Logs are never serialized or hashed as
// state: the journal holds the same exchanges, and replay rebuilds them.
type Log[T any] struct {
	prev *Log[T]
	item T
	n    int
}

func (l *Log[T]) Append(x T) *Log[T] { return &Log[T]{l, x, l.Len() + 1} }
func (l *Log[T]) Len() int {
	if l == nil {
		return 0
	}
	return l.n
}

// Last returns the newest entry. The log must not be empty.
func (l *Log[T]) Last() T { return l.item }

// All returns the entries oldest first. It costs the log's length, so the
// core calls it only to rebuild an evaluator or start a fresh session.
func (l *Log[T]) All() []T { return l.Since(0) }

// Since returns the entries after the first n, oldest first. It costs only
// the entries it returns.
func (l *Log[T]) Since(n int) []T {
	out := make([]T, max(l.Len()-n, 0))
	for i := len(out) - 1; i >= 0; i, l = i-1, l.prev {
		out[i] = l.item
	}
	return out
}

// Chain extends a running hash by one entry: H(previous, entry).
func Chain(previous string, entry any) string {
	b, err := json.Marshal(entry)
	if err != nil {
		panic(err)
	}
	h := sha256.New()
	h.Write([]byte(previous))
	h.Write([]byte{0})
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil))
}

// Evaluator is one frame's image running in its own goroutine. Between
// requests it blocks; it is never unwound to suspend.
type Evaluator interface {
	// Next continues to the frame's next end. f is the frame as the core
	// holds it now. On the first call the evaluator answers f's history
	// and runs to the first new request; on each later call f's newest
	// exchange answers the request the evaluator is waiting on.
	Next(f Frame) (End, error)
	// Stop abandons the evaluator. Its goroutine exits at its next request.
	Stop()
}

// ErrStopped is returned to an image whose evaluator was stopped.
var ErrStopped = errors.New("evaluator stopped")
var errMismatch = errors.New("request mismatch")

// Body evaluates an image, asking the conduit for each request's outcome.
type Body func(c *Conduit) (End, error)

type reply struct {
	end End
	err error
}

// Conduit connects an image goroutine to the core. It answers the frame's
// recorded history first, as a rebuild, and then blocks for live outcomes.
type Conduit struct {
	history                    []Exchange
	cursor                     int
	frame                      Frame
	mismatch                   bool
	mismatchErr                error
	body                       Body
	ends                       chan reply
	outcomes                   chan Outcome
	stop                       chan struct{}
	started, finished, stopped bool
	counter                    func() uint64
}

// Count records how the image reports executed interpreter steps.
func (c *Conduit) Count(steps func() uint64) { c.counter = steps }

// Steps reports interpreter steps executed so far. Call it only between
// Next calls, while the image is blocked or finished.
func (c *Conduit) Steps() uint64 {
	if c.counter == nil {
		return 0
	}
	return c.counter()
}

// Live prepares an evaluator for f. mismatch is the error a rebuild returns
// when the image does not repeat its recorded requests.
func Live(f Frame, mismatch error, body Body) *Conduit {
	return &Conduit{history: f.History.All(), frame: f, mismatchErr: mismatch, body: body, ends: make(chan reply), outcomes: make(chan Outcome), stop: make(chan struct{})}
}

// Frame is the frame as the core held it when it last continued the image.
func (c *Conduit) Frame() Frame { return c.frame }

// Ask returns the outcome of q: from the recorded history while rebuilding,
// and from the core after that.
func (c *Conduit) Ask(q Request) (Outcome, error) {
	if c.mismatch {
		return Outcome{}, errMismatch
	}
	if c.cursor < len(c.history) {
		e := c.history[c.cursor]
		c.cursor++
		if e.Request != q {
			c.mismatch = true
			return Outcome{}, errMismatch
		}
		return e.Outcome, nil
	}
	select {
	case c.ends <- reply{end: End{Request: &q}}:
	case <-c.stop:
		return Outcome{}, ErrStopped
	}
	select {
	case o := <-c.outcomes:
		return o, nil
	case <-c.stop:
		return Outcome{}, ErrStopped
	}
}

func (c *Conduit) run() {
	end, err := c.body(c)
	if c.mismatch || c.cursor < len(c.history) {
		end, err = End{}, c.mismatchErr
	}
	select {
	case c.ends <- reply{end, err}:
	case <-c.stop:
	}
}

func (c *Conduit) Next(f Frame) (End, error) {
	if c.finished || c.stopped {
		return End{}, errors.New("evaluator finished")
	}
	c.frame = f
	if !c.started {
		c.started = true
		go c.run()
	} else {
		c.outcomes <- f.History.Last().Outcome
	}
	r := <-c.ends
	if r.err != nil || r.end.Request == nil {
		c.finished = true
	}
	return r.end, r.err
}

func (c *Conduit) Stop() {
	if !c.stopped {
		c.stopped = true
		close(c.stop)
	}
}
