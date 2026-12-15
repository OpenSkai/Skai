// Package reconstruction compares sampled behavior. Implementations and
// challenge predictions come from independent host adapters.
package reconstruction

import (
	"context"
	"crypto/sha256"

	"errors"
	"fmt"
)

type Implementation interface {
	Evaluate(context.Context, string) (string, error)
}
type Sample struct {
	Input      string
	Prediction *string
}
type Suite struct{ Samples []Sample }
type Generator interface {
	Generate(context.Context, string, string) (string, error)
}
type Challenger interface {
	Challenge(context.Context, string, string) (Suite, error)
}
type Evidence struct {
	Inputs, Suite                                    string
	Total, Compared, Disagreements, PredictionMisses int
	Varied, TestsPassed                              bool
}

func (e Evidence) Matched() bool {
	return e.Inputs != "" && e.Suite != "" && e.TestsPassed && e.Varied && e.Total >= Baseline && e.Compared == e.Total && e.Disagreements == 0
}
func Verify(ctx context.Context, inputs string, s Suite, original, candidate Implementation) (Evidence, error) {
	// Preserve byte identity even for invalid UTF-8.
	hash := sha256.New()
	for _, sample := range s.Samples {
		fmt.Fprintf(hash, "%d:%s", len(sample.Input), sample.Input)
		if sample.Prediction == nil {
			fmt.Fprint(hash, "-")
		} else {
			fmt.Fprintf(hash, "%d:%s", len(*sample.Prediction), *sample.Prediction)
		}
	}
	e := Evidence{Inputs: inputs, Suite: fmt.Sprintf("%x", hash.Sum(nil)), Total: len(s.Samples)}
	if e.Total < Baseline {
		return e, errors.New("insufficient samples")
	}
	var first string
	for i, x := range s.Samples {
		if err := ctx.Err(); err != nil {
			return e, err
		}
		a, err := original.Evaluate(ctx, x.Input)
		if err != nil {
			return e, err
		}
		b, err := candidate.Evaluate(ctx, x.Input)
		if err != nil {
			return e, err
		}
		if i == 0 {
			first = a
		} else if a != first {
			e.Varied = true
		}
		if a != b {
			e.Disagreements++
		}
		if x.Prediction != nil && *x.Prediction != a {
			e.PredictionMisses++
		}
		e.Compared++
	}
	return e, nil
}
