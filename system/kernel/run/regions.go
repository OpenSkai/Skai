package run

import (
	"fmt"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/node"
	"skyra/system/kernel/process"
	"slices"
	"strings"
)

func (r Run) limits(p node.Program) node.Caps {
	var c, h node.Caps
	if p.Caps != nil {
		c = *p.Caps
	}
	if r.Authority.Caps != nil {
		h = *r.Authority.Caps
	}
	return c.Effective(h)
}

func overlaps(a, b string) bool {
	return capabilities.Within(a, b) || capabilities.Within(b, a)
}

// Ancestors lend their region until the descendant releases it. A sibling
// or an active descendant with a conflicting binding forbids the request.
func (r Run) conflict(owner int, name string) bool {
	for id, f := range r.Frames {
		if f.Finished {
			continue
		}
		ancestor := false
		for n := owner; n != 0; n = r.Frames[n].Parent {
			if id == n {
				ancestor = true
				break
			}
		}
		if ancestor {
			continue
		}
		for _, b := range f.Descriptors {
			if slices.ContainsFunc(b.Rights, capabilities.Mutates) && overlaps(name, b.Path) {
				return true
			}
		}
	}
	return false
}

func (r Run) atLimit(kind string, limits node.Caps) bool {
	if kind == "" {
		return false
	}
	cap := limits.Exec
	if kind == "model" {
		cap = limits.Model
	}
	for _, w := range r.Outstanding {
		if !w.Parked && w.Execute != nil && w.Execute.Definition().Kind == kind {
			cap--
		}
	}
	return cap <= 0
}

func (r *Run) wakeQueued(kind string) {
	if kind == "" {
		return
	}
	for id := 1; id <= len(r.Frames); id++ {
		f := r.Frames[id]
		if !f.Finished && f.Queued == kind {
			r.frame(id).Queued = ""
			r.Runnable = append(r.Runnable, id)
			return
		}
	}
}

func (r *Run) invalidate(frame, tx int, name string) {
	r.forget(name)
	// A read can capture the old inode before a concurrent rename yet return
	// after its commit. Warn conservatively when that read succeeds.
	for id, w := range r.Outstanding {
		x := w.Execute
		if x == nil || x.Pipeline != nil || x.Path == "" || x.Definition().Mutates || !overlaps(x.Path, name) {
			continue
		}
		if level := r.Frames[w.Frame].Wait.Level; level > 0 {
			w.ConcurrentWrites = append(slices.Clone(w.ConcurrentWrites), fmt.Sprintf("$%d may be stale: %s was written by frame %d at transaction %d during read %d.", level, name, frame, tx, id))
			r.Outstanding[id] = w
		}
	}
	for id, f := range r.Frames {
		if f.Finished {
			continue
		}
		for _, source := range f.Reads.All() {
			if !overlaps(source.Path, name) {
				continue
			}
			f = r.frame(id)
			f.Notices = append(f.Notices, fmt.Sprintf("$%d is stale: %s was written by frame %d at transaction %d after it was read at transaction %d.", source.Level, name, frame, tx, source.Transaction))
		}
	}
}

func (r *Run) observe(w Work, tx int, o *Observation) {
	f := r.frame(w.Frame)
	if x := w.Execute; x != nil {
		def := capabilities.Definition(x.Operation)

		if o.Outcome.Error == "" && !o.Failed {
			switch def.Change {
			case capabilities.SetsDirectory:
				f.Directory = x.Path
				o.Outcome.Value = x.Path
			}
			if o.FullFile && !def.Mutates && x.Path != "" && len(w.ConcurrentWrites) == 0 {
				r.remember(x.Path, o.Outcome.Value)
			}
			if def.Mutates && x.Path != "" {
				r.invalidate(f.ID, tx, x.Path)
			}
			if !def.Mutates && f.Wait.Level > 0 && x.Path != "" {
				origin := process.Origin{Level: f.Wait.Level, Path: x.Path, Transaction: tx}
				f.Notices = append(f.Notices, w.ConcurrentWrites...)
				f.Reads = f.Reads.Append(origin)
				f.ReadsHash = process.Chain(f.ReadsHash, origin)
			}
		}
		if def.Change == capabilities.AdvancesConversation {
			c := r.Conversations[f.ID]
			c.Session = Session{}
			if o.Outcome.Error == "" {
				c.Session = o.Session
				ex := Exchange{x.Value, o.Outcome.Value}
				c.Context = c.Context.Append(ex)
				c.Length++
				c.Hash = process.Chain(c.Hash, ex)
			}
			r.Conversations[f.ID] = c
		}
	}
	r.resume(f, o.Outcome)
}

func modelInput(f *process.Frame, v string) string {
	if len(f.Notices) == 0 {
		return v
	}
	v = strings.Join(f.Notices, "\n") + "\n" + v
	f.Notices = nil
	return v
}
