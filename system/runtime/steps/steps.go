// Package steps runs a built-in Go program up to its next effect boundary.
// The Go stack is disposable. Only receipts from committed observations may
// answer earlier calls when reconstructing it. Journal replay doesn't run Go
// programs or touch the workspace.
package steps

import (
	"context"
	"errors"
	"skyra/system/kernel/node"
	"skyra/system/kernel/process"
	"skyra/system/kernel/run"
	"time"
)

type key struct{}
type cursor struct {
	flow     *process.Pipeline
	parallel []process.Stage
	index    int
	receipt  *process.Receipt
	next     *process.Stage
	stamp    time.Time
	err      error
}

func Run(ctx context.Context, x run.Execute, invoke func(context.Context, run.Execute) (run.Observation, error)) (out run.Observation, err error) {
	if x.Pipeline == nil {
		return invoke(ctx, x)
	}
	c := &cursor{flow: x.Pipeline}
	// A private token unwinds through the ordinary cleanup defers in native
	// tools. No unrelated panic is converted into a successful suspension.
	defer func() {
		if token := recover(); token != nil {
			if token != c {
				panic(token)
			}
			out = run.Observation{Next: c.next, Parallel: c.parallel}
			err = c.err
		}
		if len(c.parallel) > 0 {
			out = run.Observation{Parallel: c.parallel}
		}
		out.Receipt = c.receipt
	}()
	out, err = invoke(context.WithValue(ctx, key{}, c), x)
	if err == nil && (c.index < len(c.flow.Done) || c.flow.Next.Name != "plan" && c.receipt == nil) {
		err = errors.New("composite inputs changed before the authorized step")
	}
	return
}

type Edit struct{ Before, After, Report string }

func Do(ctx context.Context, name, kind, path string, input any, perform func() (string, error)) (string, error) {
	c, _ := ctx.Value(key{}).(*cursor)
	if c == nil {
		return perform()
	}
	stage := process.Stage{Name: name, Kind: kind, Path: path, Input: node.Digest(input)}
	switch data := input.(type) {
	case Edit:
		stage.Before = node.Hash(data.Before)
		stage.After = node.Hash(data.After)
		stage.Success = data.Report
	case []byte:
		if name == "challenge" || name == "record" {
			stage.Before = run.Absent
			stage.After = node.Hash(string(data))
		}
	}
	if name == "record" {
		stage.Time = c.stamp
	}
	mismatch := func() { c.err = errors.New("composite input changed at " + name); panic(c) }
	if c.index < len(c.flow.Done) {
		prior := c.flow.Done[c.index]
		if prior.Stage != stage {
			mismatch()
		}
		c.index++
		if prior.Outcome.Error != "" {
			return prior.Outcome.Value, errors.New(prior.Outcome.Error)
		}
		return prior.Outcome.Value, nil
	}
	if c.flow.Branch && c.flow.Next != stage {
		mismatch()
	}
	if len(c.parallel) > 0 {
		panic(c)
	}
	if c.flow.Next.Name == "plan" || c.receipt != nil {
		c.next = &stage
		panic(c)
	}
	if stage != c.flow.Next {
		mismatch()
	}
	value, err := perform()
	c.receipt = &process.Receipt{Stage: stage, Outcome: process.Outcome{Value: value}}
	if err != nil {
		c.receipt.Outcome.Error = err.Error()
	}
	if c.flow.Branch {
		panic(c)
	}
	return value, err
}

// Stamps enter the journal before publication so the filename is stable.
func Timestamp(ctx context.Context) time.Time {
	c, _ := ctx.Value(key{}).(*cursor)
	if c != nil {
		c.stamp = time.Now().UTC()
		if c.index < len(c.flow.Done) {
			c.stamp = c.flow.Done[c.index].Stage.Time
		} else if c.flow.Next.Name == "record" {
			c.stamp = c.flow.Next.Time
		}
		return c.stamp
	}
	return time.Now().UTC()
}

func Publish(ctx context.Context, name, kind, path string, input any, fn func() error) error {
	_, err := Do(ctx, name, kind, path, input, func() (string, error) { return "", fn() })
	return err
}

// Applied returns the pre-edit report for the post-edit evidence check.
// Re-entering source validation would reject the newly applied revision.
func Applied(ctx context.Context) string {
	c, _ := ctx.Value(key{}).(*cursor)
	if c == nil || len(c.flow.Done) == 0 || c.flow.Done[0].Stage.Name != "apply" {
		return ""
	}
	c.index++
	return c.flow.Done[0].Outcome.Value
}

// Independent collects adjacent private checks for a fork. While planning,
// the caller must be able to describe the next check without this result.
// Each worker reconstructs its own private staging directory. The join
// consumes both receipts in declaration order, independent of completion.
func Independent(ctx context.Context, name, kind, path string, input any, perform func() (string, error)) (string, error) {
	c, _ := ctx.Value(key{}).(*cursor)
	if c != nil && c.index == len(c.flow.Done) {
		stage := process.Stage{Name: name, Kind: kind, Path: path, Input: node.Digest(input)}
		if c.flow.Branch {
			if stage != c.flow.Next {
				return "", nil
			}
		} else if c.flow.Next.Name == "plan" || c.receipt != nil {
			c.parallel = append(c.parallel, stage)
			return "", nil
		}
	}
	return Do(ctx, name, kind, path, input, perform)
}

// ExistingChallenge handles the native service's early return for a suite
// already published before the crash. Its content must match the witness.
func ExistingChallenge(ctx context.Context, hash string) {
	c, _ := ctx.Value(key{}).(*cursor)
	if c == nil || len(c.flow.Done) == 0 {
		return
	}
	s := c.flow.Done[len(c.flow.Done)-1].Stage
	if s.Name == "challenge" && s.After == hash {
		c.index = len(c.flow.Done)
	}
}
