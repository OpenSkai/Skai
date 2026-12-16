package studio

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"skyra/system/image/studio/act"
	"skyra/system/kernel/run"
	"skyra/system/runtime/executables"
)

// Translate Studio's argv dialect into the same logical mutation the
// workspace adapter will perform. No command is executed by the probe.
func (r *Runtime) Prepare(ctx context.Context, x run.Execute) (run.Expectation, error) {
	var c Call
	if err := json.Unmarshal([]byte(x.Value), &c); err != nil {
		return run.Expectation{}, err
	}
	e, composite, err := Bind(c.Exec, x, r.Node.Directory)
	if err != nil || composite || e.FlagCount != 0 || len(e.Argv) != map[string]int{"write": 3, "edit": 4, "mkdir": 2}[x.Operation] {
		return run.Expectation{}, errors.New("invalid mutation")
	}
	switch x.Operation {
	case "write":
		x.Value = e.Argv[2]
	case "edit":
		data, _ := json.Marshal(executables.Edit{Old: e.Argv[2], New: e.Argv[3]})
		x.Value = string(data)
	}
	root, err := os.Open(r.Node.Directory)
	if err != nil {
		return run.Expectation{}, err
	}
	defer root.Close()
	return (&executables.Runtime{Root: root, MaxBytes: 64 << 20}).Prepare(ctx, x)
}
func (r *Runtime) Current(ctx context.Context, x run.Execute) (string, error) {
	return inspectPath(ctx, r.Node.Directory, x)
}
func (s ProjectService) Current(ctx context.Context, x run.Execute) (string, error) {
	return inspectPath(ctx, s.Directory, x)
}
func inspectPath(ctx context.Context, dir string, x run.Execute) (string, error) {
	if x.Pipeline != nil {
		x.Path = x.Pipeline.Next.Path
	}
	root, err := os.Open(dir)
	if err != nil {
		return "", err
	}
	defer root.Close()
	hash, err := (&executables.Runtime{Root: root, MaxBytes: 64 << 20}).Current(ctx, x)
	if x.Pipeline != nil && errors.Is(err, os.ErrNotExist) {
		return run.Absent, nil
	}
	return hash, err
}
func (r *Runtime) Success(x run.Execute) (o run.Observation) {
	var c Call
	_ = json.Unmarshal([]byte(x.Value), &c)
	b, _ := json.Marshal(act.Observation{Origin: c.Exec.Directory, Stdout: "Confirmed interrupted " + x.Operation + " at " + x.Path})
	o.Outcome.Value = string(b)
	return
}
