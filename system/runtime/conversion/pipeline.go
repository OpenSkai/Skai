package conversion

import (
	"context"
	"errors"
	"skyra/system/kernel/node"
	"skyra/system/runtime/reconstruction"
)

// The host stages and tests a candidate in its own environment. Candidate
// code never runs in the interpreter or the journal writer.
type Stage interface {
	Implementations(context.Context, Candidate, string) (original, candidate reconstruction.Implementation, err error)
	Test(context.Context, Candidate) error
}
type Pipeline struct {
	Generator  reconstruction.Generator
	Challenger reconstruction.Challenger
	Stage      Stage
}
type Draft struct {
	Signature, Intent, Original string
	Inputs                      Candidate
}
type Proposal struct {
	Source string
	Review Review
}

// Propose supplies only signature and intent to each independent author.
// Approval is deliberately absent from the generated review.
func (p Pipeline) Propose(ctx context.Context, d Draft) (Proposal, error) {
	var out Proposal
	if p.Generator == nil || p.Challenger == nil || p.Stage == nil {
		return out, errors.New("missing reconstruction adapter")
	}
	if d.Inputs.Revision == "" || d.Inputs.Staged == "" || d.Inputs.Path == "" || d.Intent == "" {
		return out, errors.New("missing staged inputs")
	}
	source, err := p.Generator.Generate(ctx, d.Signature, d.Intent)
	if err != nil {
		return out, err
	}
	suite, err := p.Challenger.Challenge(ctx, d.Signature, d.Intent)
	if err != nil {
		return out, err
	}
	inputs := d.Inputs
	inputs.Intent = node.Hash(d.Intent)
	inputs.Original = node.Hash(d.Original)
	inputs.Candidate = node.Hash(source)
	original, candidate, err := p.Stage.Implementations(ctx, inputs, source)
	if err != nil {
		return out, err
	}
	cases := reconstruction.Samples(d.Original, d.Intent, suite)
	evidence, err := reconstruction.Verify(ctx, node.Digest(inputs), cases, original, candidate)
	if err != nil {
		return out, err
	}
	if err = p.Stage.Test(ctx, inputs); err != nil {
		return out, err
	}
	evidence.TestsPassed = true
	return Proposal{source, Review{Inputs: inputs, Evidence: evidence}}, nil
}
