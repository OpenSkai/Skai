package run

import "skyra/system/kernel/process"

// Cache keeps live evaluators keyed by run, frame and history position. It
// is not run state: a hit continues an evaluator that has consumed exactly
// the frame's recorded history, and a miss rebuilds one from the pinned
// source and that history. Either way the evaluator yields the same end.
type Cache struct {
	live map[liveKey]*liveEntry
	// Starts counts evaluators started, Continues live continuations and
	// Hits repeated ends at an unchanged position.
	Starts, Continues, Hits int
}

type liveKey struct {
	run   string
	frame int
}

type liveEntry struct {
	ev process.Evaluator
	// The history the evaluator has consumed, and the end it yielded.
	length int
	hash   string
	end    process.End
}

func NewCache() *Cache { return &Cache{live: map[liveKey]*liveEntry{}} }

// Close stops every live evaluator.
func (c *Cache) Close() {
	if c == nil {
		return
	}
	for k, e := range c.live {
		e.ev.Stop()
		delete(c.live, k)
	}
}

// Live reports how many evaluators are running.
func (c *Cache) Live() int {
	if c == nil {
		return 0
	}
	return len(c.live)
}

func (m Machine) start(source, directory string, f process.Frame, steps int) (process.Evaluator, error) {
	if m.Interpreter != nil {
		return m.Interpreter.Start(source, directory, f, steps)
	}
	return process.Start(source, directory, f, steps)
}

// end runs the frame to its next end, on the live path when it can.
func (m Machine) end(runID, source, directory string, f process.Frame, steps int) (process.End, error) {
	c := m.Cache
	if c == nil {
		ev, err := m.start(source, directory, f, steps)
		if err != nil {
			return process.End{}, err
		}
		defer ev.Stop()
		return ev.Next(f)
	}
	k := liveKey{runID, f.ID}
	if e := c.live[k]; e != nil {
		switch {
		case e.length == f.HistoryLen && e.hash == f.HistoryHash:
			c.Hits++
			return e.end, nil
		case e.length+1 == f.HistoryLen && e.end.Request != nil && *e.end.Request == f.History.Last().Request && process.Chain(e.hash, f.History.Last()) == f.HistoryHash:
			c.Continues++
			end, err := e.ev.Next(f)
			return c.keep(k, e, f, end, err)
		}
		// The history does not extend what this evaluator saw.
		e.ev.Stop()
		delete(c.live, k)
	}
	ev, err := m.start(source, directory, f, steps)
	if err != nil {
		return process.End{}, err
	}
	c.Starts++
	end, err := ev.Next(f)
	return c.keep(k, &liveEntry{ev: ev}, f, end, err)
}

func (c *Cache) keep(k liveKey, e *liveEntry, f process.Frame, end process.End, err error) (process.End, error) {
	if err != nil || end.Request == nil {
		e.ev.Stop()
		delete(c.live, k)
		return end, err
	}
	e.length, e.hash, e.end = f.HistoryLen, f.HistoryHash, end
	c.live[k] = e
	return end, nil
}

// sweep stops evaluators for frames that finished or were cancelled, and
// every evaluator of a completed run.
func (c *Cache) sweep(r Run) {
	if c == nil {
		return
	}
	for k, e := range c.live {
		if k.run != r.ID {
			continue
		}
		if f := r.Frames[k.frame]; r.Complete || f == nil || f.Finished {
			e.ev.Stop()
			delete(c.live, k)
		}
	}
}
