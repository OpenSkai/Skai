// Package plan runs the Human's Plan actions on the workspace root. Each
// action is one kernel run: queries and intent edits read or save the
// project, and the reconstruction loop runs as recorded pipeline steps.
package plan

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"skyra/system/kernel/run"
	"skyra/system/runtime/executables"
	"skyra/system/runtime/steps"
	"slices"
	"strings"

	project "skyra/system/runtime/project"
	reconstruct "skyra/system/runtime/reconstruction/native"
)

// Service is reachable only from the Human's Plan channel. It runs exactly
// one operation, the one the button press approved.
type Service struct {
	Directory, Operation, Revision string
	// Ask runs an isolated model session for reconstruction. The host
	// supplies it. Without one, reconstruction fails before any model call.
	Ask reconstruct.Ask
}

func (s Service) Exec(ctx context.Context, x run.Execute) (run.Observation, error) {
	return steps.Run(ctx, x, s.exec)
}
func (s Service) exec(ctx context.Context, x run.Execute) (run.Observation, error) {
	var o run.Observation
	if x.Operation != "plan."+s.Operation || x.Path != "." || x.FD != 3 {
		return o, errors.New("project operation mismatch")
	}
	root, err := os.OpenRoot(s.Directory)
	if err != nil {
		return o, err
	}
	defer root.Close()
	var output bytes.Buffer
	err = s.invoke(ctx, root, strings.NewReader(x.Value), &output)
	o.Outcome.Value = output.String()
	return o, err
}
func (service Service) invoke(ctx context.Context, root *os.Root, in io.Reader, out io.Writer) error {
	var err error
	var s project.Snapshot
	switch op := service.Operation; op {
	case "challenge":
		var q reconstruct.Request
		if err = json.NewDecoder(in).Decode(&q); err != nil {
			return err
		}
		if s, err = project.Scan(root); err != nil {
			return err
		}
		// The challenge is scoped to the node revision the Human reviewed.
		if n, ok := s.Project.Nodes[q.Node]; !ok || s.Project.ID != q.TreeID || n.Revision != q.Revision {
			return errors.New("project or node changed, reload Plan and review again")
		}
		suite, err := reconstruct.GenerateChallenge(ctx, root, &s, q.Node, service.Ask)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(suite)
	case "reconstruct", "verify", "build", "apply":
		var q reconstruct.Request
		if err = json.NewDecoder(in).Decode(&q); err != nil {
			return err
		}
		result, err := reconstruct.Run(ctx, root, op, q, service.Ask)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(result)
	case "candidates":
		s, err = project.Scan(root)
		if err != nil {
			return err
		}
		ids := []string{}
		blocked := map[string]string{}
		diagnostics := map[string]string{}
		for id := range s.Project.Nodes {
			n := s.Project.Nodes[id]
			if n.Kind != "function" && n.Kind != "method" {
				continue
			}
			if reason, detail := reconstruct.Eligibility(root, &s, id); reason == "" {
				ids = append(ids, id)
			} else {
				blocked[id] = reason
				if detail != "" {
					diagnostics[id] = detail
				}
			}
		}
		slices.Sort(ids)
		return json.NewEncoder(out).Encode(struct {
			Revision    string            `json:"revision"`
			IDs         []string          `json:"ids"`
			Diagnostics map[string]string `json:"diagnostics"`
			Blocked     map[string]string `json:"blocked"`
		}{s.Project.Revision, ids, diagnostics, blocked})
	case "scan", "import":
		s, err = project.Scan(root)
		if err == nil && op == "import" {
			s, err = project.Save(root, s)
		}
	case "show":
		ref := "HEAD"
		if service.Revision != "" {
			ref = service.Revision
		}
		s, err = project.Show(root, ref)
	case "source":
		var i project.Implementation
		if err = json.NewDecoder(in).Decode(&i); err != nil {
			return err
		}
		ref := ""
		if service.Revision != "" {
			ref = service.Revision
		}
		text, err := project.Source(root, i, ref)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(text)
	case "intent":
		var edit project.IntentEdit
		if err = json.NewDecoder(in).Decode(&edit); err != nil {
			return err
		}
		s, err = project.ApplyIntent(root, edit)
	case "save":
		var req struct {
			Snapshot          project.Snapshot
			Node, Goal, Child string
		}
		if err = json.NewDecoder(in).Decode(&req); err != nil {
			return err
		}
		s = req.Snapshot
		if req.Node != "" {
			if req.Child != "" {
				req.Node = s.Project.Add(req.Node, req.Child)
			}
			if err = s.Project.SetIntent(req.Node, req.Goal); err != nil {
				return err
			}
		}
		s, err = project.Save(root, s)
	default:
		return fmt.Errorf("unknown operation %q", op)
	}
	if err != nil {
		return err
	}
	return json.NewEncoder(out).Encode(s)
}

// Current fingerprints the file a pipeline step was about to change, so
// recovery can tell whether the interrupted step happened.
func (s Service) Current(ctx context.Context, x run.Execute) (string, error) {
	if x.Pipeline != nil {
		x.Path = x.Pipeline.Next.Path
	}
	root, err := os.Open(s.Directory)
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
