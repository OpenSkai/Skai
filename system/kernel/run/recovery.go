package run

import (
	"errors"
	"skyra/system/kernel/capabilities"
	"skyra/system/kernel/catalog"
	"skyra/system/kernel/node"
	"skyra/system/kernel/process"
	"slices"
)

// Expectation contains only fingerprints, never the contents of an edited file.
type Expectation struct{ Before, After string }

const Absent = "absent"
const Directory = "directory"

type Resolution string

const (
	Repeated  Resolution = "repeat"
	Witnessed Resolution = "witness"
	Human     Resolution = "human"
)

type Decision string

const (
	Keep    Decision = "keep"
	Retry   Decision = "retry"
	Abandon Decision = "abandon"
)

// A probe is a separately committed read, never returned to the image.
// Re-ticking the same frame reuses its request, this time with its proof.
func (r *Run) prepare(w *Work) {
	x := w.Execute
	if !r.Probes || x == nil || capabilities.Definition(x.Operation).Recovery != capabilities.Witness {
		return
	}
	if e, ok := r.Prepared[w.Frame]; ok {
		delete(r.Prepared, w.Frame)
		x.Expected = &e
	} else if known := r.expect(x); known != nil {
		x.Expected = known
	} else {
		x.Probe = true
	}
}

func (r *Run) resolve(p node.Program, w Work, tx int, a *Response) error {
	f := r.frame(w.Frame)
	if !w.Parked && w.Execute != nil {
		r.wakeQueued(w.Execute.Definition().Kind)
	}
	if a.Source != "" && a.Source != Human && a.Source != Witnessed && a.Source != Repeated {
		return ErrResponse
	}
	switch a.Decision {
	case Retry:
		if w.Execute != nil {
			r.forget(w.Execute.Path)
		}
		if a.Source != Human && a.Source != Witnessed {
			return ErrResponse
		}
		r.Runnable = append(r.Runnable, w.Frame)
		return nil
	case Abandon:
		if a.Source != Human {
			return ErrResponse
		}
		r.finish(f, process.Outcome{Error: "frame abandoned by human"})
		return nil
	case Keep:
		if a.Source != Human {
			return ErrResponse
		}
		a.Observation.Outcome = process.Outcome{Error: "human retained current contents"}
	case "":
	default:
		return ErrResponse
	}
	o := a.Observation
	if x := w.Execute; x != nil && x.Probe && o.Outcome.Error == "" {
		if o.Proof == nil || o.Proof.Before == "" || o.Proof.After == "" {
			return errors.New("missing expectation")
		}
		if r.Prepared == nil {
			r.Prepared = map[int]Expectation{}
		}
		r.Prepared[f.ID] = *o.Proof
		r.Runnable = append(r.Runnable, f.ID)
		return nil
	}
	if f.Pipeline != nil {
		return r.stageResult(p, w, tx, o)
	}
	r.observe(w, tx, o)
	return nil
}

// FileSnapshot is a bounded index into already committed observations.
// Its contents are reconstructed from the event chain. A miss costs one
// probe. Dispatch checks the live hash even on a hit.
type FileSnapshot struct{ Path, Contents string }

func (r *Run) forget(path string) {
	if len(r.Known) > 0 {
		r.Known = slices.DeleteFunc(slices.Clone(r.Known), func(f FileSnapshot) bool { return overlaps(path, f.Path) })
	}
}
func (r *Run) remember(path, value string) {
	r.forget(path)
	const maxFiles = 16
	if len(r.Known) == maxFiles {
		r.Known = r.Known[1:]
	}
	r.Known = append(r.Known, FileSnapshot{path, value})
}
func (r *Run) expect(x *Execute) *Expectation {
	for _, file := range r.Known {
		if file.Path == x.Path {
			if after, ok := catalog.Replacement(x.Operation, x.Value, file.Contents); ok {
				return &Expectation{Before: node.Hash(file.Contents), After: node.Hash(after)}
			}
		}
	}
	return nil
}
