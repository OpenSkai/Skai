package reconstruction

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	project "skyra/typesys-prototype/experiment/86-living-tree"
)

type fileEdit struct {
	before, after []byte
	rel           string
	mode          os.FileMode
}

type batch struct {
	targets []target
	edits   map[string]*fileEdit
	hash    string
}

// Recreate the entire module on both proposal and acceptance. A later edit
// in a file must be spliced first so all offsets refer to the same original.
func prepareBatch(r *os.Root, s *project.Snapshot, d project.Draft, dir string) (batch, error) {
	b := batch{edits: map[string]*fileEdit{}}
	if err := d.ValidateRecords(); err != nil {
		return b, err
	}
	if len(d.Changes) == 0 || strings.TrimSpace(d.Message) == "" || s.Historical || d.TreeRevision == "" {
		return b, errors.New("empty batch or changed tree, refresh and propose again")
	}
	seen := map[string]bool{}
	order := []int{}
	var first Request
	challenges := map[string]string{}
	for i, c := range d.Changes {
		if c.Source == nil || seen[c.Node] {
			return b, errors.New("expected one implementation per node")
		}
		seen[c.Node] = true
		q := Request{TreeID: d.TreeID, Branch: d.Branch, Head: d.Head, Node: c.Node, Revision: c.Revision, Candidate: c.Goal}
		if i == 0 {
			first = q
		}
		t, err := revisionTarget(r, s, q, c.Source.Plan)
		if err != nil {
			return b, err
		}

		if t.compatibility && len(t.challenge.Cases) == 0 {
			return b, errors.New("missing draft challenge")
		}
		if len(t.priorInputs) > 0 {
			raw, _ := json.Marshal(t.priorInputs)
			challenges["prior:"+c.Node] = digest(raw)
		}
		if t.challenge.Hash != "" {
			challenges[c.Node] = t.challenge.Hash
		}
		candidate, err := t.validate(c.Goal)
		if err != nil || candidate != c.Goal {
			return b, fmt.Errorf("invalid candidate for %s", t.name)
		}
		if prev := b.edits[t.path]; prev != nil && !bytes.Equal(t.data, prev.before) {
			return b, errors.New("file changed while gathering implementations")
		}
		if b.edits[t.path] == nil {
			info, err := r.Lstat(t.path)
			if err != nil || !info.Mode().IsRegular() {
				return b, errors.New("expected regular Go source")
			}
			b.edits[t.path] = &fileEdit{before: t.data, after: t.data, mode: info.Mode().Perm()}
		}
		b.targets = append(b.targets, t)
		order = append(order, i)
	}
	slices.SortFunc(order, func(i, j int) int { return b.targets[j].start - b.targets[i].start })
	for _, i := range order {
		t := b.targets[i]
		edit := b.edits[t.path]
		edit.after = []byte(string(edit.after[:t.start]) + d.Changes[i].Goal + string(edit.after[t.end:]))
	}
	_, hash, err := stageModule(r, b.targets[0], first, dir, b.edits)
	if err != nil {
		return b, err
	}
	originals := map[string]string{}
	for path, f := range b.edits {
		if f.rel == "" {
			return b, errors.New("use one Go module per implementation commit")
		}
		originals[path] = digest(f.before)
	}
	inputs := []any{"batch-v1", hash, originals}
	if len(challenges) > 0 {
		inputs = append(inputs, challenges)
	}
	raw, _ := json.Marshal(inputs)
	b.hash = digest(raw)
	return b, nil
}

func VerifyBatch(ctx context.Context, r *os.Root, s *project.Snapshot, d project.Draft) (project.Proposal, error) {
	var p project.Proposal
	dir, err := os.MkdirTemp("", "skyra-batch-")
	if err != nil {
		return p, err
	}
	defer os.RemoveAll(dir)
	b, err := prepareBatch(r, s, d, dir)
	if err != nil {
		return p, err
	}
	d.Batch = b.hash
	packages := map[string][]Check{}
	ready := true
	for i, t := range b.targets {
		if ctx.Err() != nil {
			return p, ctx.Err()
		}
		c := &d.Changes[i]
		report := Report{Samples: SamplePlan(), Review: t.review}
		report.verify(ctx, t, dir, b.edits[t.path].rel, b.hash, packages)
		if ctx.Err() != nil {
			return p, ctx.Err()
		}
		c.Name = t.name
		c.Parents = strings.Split(filepath.ToSlash(t.path), "/")
		c.Previous = string(t.data[t.start:t.end])
		c.PreviousID = digest([]byte(c.Previous))
		c.ProposedID = digest([]byte(c.Goal))
		c.Source.Intent = t.Intent
		c.Source.Status = report.VerificationOutcome()
		c.Source.Compared = report.Samples.Compared
		c.Source.ChallengeSHA = report.Samples.ChallengeSHA
		report.differences = bindCases(Request{TreeID: d.TreeID, Node: c.Node, Revision: c.Revision, Candidate: c.Goal}, t.Intent, &report)
		compat, err := classifyChanges(c, &report, d.Records)
		if err != nil {
			return p, err
		}
		ready = ready && (report.Verified == b.hash || c.Source.Status == "intentional")
		var details strings.Builder
		fmt.Fprintf(&details, "%d of %d inputs compared · %d differences\n", report.Samples.Compared, report.Samples.Total, report.Samples.Mismatches)
		details.WriteString(compat)
		if len(report.Samples.ChallengeResults) > 0 {
			fmt.Fprintf(&details, "Isolated challenges · %d\n", len(report.Samples.ChallengeResults))
			for _, row := range report.Samples.ChallengeResults {
				prediction := row.Expected
				if row.Agreement == "unsure" {
					prediction = "unsure"
				}
				fmt.Fprintf(&details, "%s · original %s · candidate %s · challenger %s · %s\n", row.Input, row.Original, row.Candidate, prediction, strings.ReplaceAll(row.Agreement, "_", " "))
			}
		} else if len(report.Samples.Challenges) > 0 {
			fmt.Fprintf(&details, "Isolated challenge inputs · %d\n%s\n", len(report.Samples.Challenges), strings.Join(report.Samples.Challenges, "  "))
		}
		if report.Warning != "" {
			fmt.Fprintln(&details, report.Warning)
		}
		for _, ex := range report.Samples.Examples {
			if ex.Agreement == "" {
				fmt.Fprintf(&details, "%s input %s · original %s · candidate %s\n", ex.Source, ex.Input, ex.Original, ex.Candidate)
			}
		}
		for _, check := range report.Checks {
			if check.Passed {
				fmt.Fprintln(&details, check.Name+" passed")
			} else if check.Name != "Behavior" || report.Counterexample == nil {
				fmt.Fprintln(&details, check.Name+" failed\n"+check.Detail)
			}
		}
		c.Source.Details = strings.TrimSpace(details.String())
	}
	p = project.NewImplementationProposal(d)
	if ready {
		// Only a complete match or fully explained comparison issues a receipt. The ID covers every
		// displayed diff and check as well as the staged input fingerprint.
		err = r.WriteFile(".skyra/batch-"+p.ID, []byte(b.hash), 0600)
	}
	return p, err
}

// Reverify runs native checks only on explicit request. The existing proposal
// remains untouched and requires a separate acceptance.
func Reverify(ctx context.Context, r *os.Root, p project.Proposal) (project.Proposal, error) {
	var empty project.Proposal
	if !p.Valid() || p.Batch == "" {
		return empty, errors.New("expected a published implementation batch")
	}
	decisions, err := project.ReviewDecisions(r, map[string]*project.Proposal{p.ID: &p})
	if err != nil {
		return empty, err
	}
	if len(decisions) > 0 {
		return empty, errors.New("this review is already closed")
	}
	s, err := project.Scan(r)
	if err != nil {
		return empty, err
	}
	d := p.Draft
	d.TreeRevision = s.Project.Revision
	d.Changes = slices.Clone(p.Changes)
	for i, c := range d.Changes {
		if c.Source == nil {
			return empty, errors.New("missing implementation")
		}
		d.Changes[i].Source = &project.ImplementationReview{Ref: c.Source.Ref, Plan: c.Source.Plan}
	}
	fresh, err := VerifyBatch(ctx, r, &s, d)
	if err != nil {
		return empty, err
	}
	if !p.SameEdits(fresh) {
		return empty, errors.New("changes differ from the original proposal")
	}
	return fresh, nil
}

func ApplyBatch(r *os.Root, s project.Snapshot, p project.Proposal) (func() error, error) {
	proof, err := r.ReadFile(".skyra/batch-" + p.ID)
	if err != nil || string(proof) != p.Batch {
		return nil, errors.New("missing combined verification, propose again")
	}
	dir, err := os.MkdirTemp("", "skyra-approve-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	b, err := prepareBatch(r, &s, p.Draft, dir)
	if err != nil {
		return nil, err
	}
	if b.hash != p.Batch {
		return nil, project.ErrReverify
	}
	paths := []string{}
	for path, f := range b.edits {
		if !bytes.Equal(f.before, f.after) {
			paths = append(paths, path)
		}
	}
	slices.Sort(paths)
	return replaceFiles(r, paths, b.edits)
}

func replaceFiles(r *os.Root, paths []string, edits map[string]*fileEdit) (func() error, error) {
	replace := func(path string, from, to []byte) error {
		tmp := filepath.Join(filepath.Dir(path), ".skyra-"+rand.Text())
		file, err := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return err
		}
		defer r.Remove(tmp)
		_, err = file.Write(to)
		err = errors.Join(err, file.Chmod(edits[path].mode), file.Close())
		if err != nil {
			return err
		}
		info, err := r.Lstat(path)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != edits[path].mode {
			return fmt.Errorf("%s mode changed during application", path)
		}
		current, err := r.ReadFile(path)
		if err != nil || !bytes.Equal(current, from) {
			return fmt.Errorf("%s changed during application", path)
		}
		return r.Rename(tmp, path)
	}
	applied := 0
	undo := func() error {
		var err error
		for i := applied - 1; i >= 0; i-- {
			path := paths[i]
			f := edits[path]
			err = errors.Join(err, replace(path, f.after, f.before))
		}
		return err
	}
	for _, path := range paths {
		f := edits[path]
		if err := replace(path, f.before, f.after); err != nil {
			return nil, errors.Join(err, undo())
		}
		applied++
	}
	return undo, nil
}
