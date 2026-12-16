package studio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"skyra/system/kernel/run"
	"skyra/system/runtime/steps"
	"slices"
	"strings"

	project "skyra/system/runtime/project"
	reconstruct "skyra/system/runtime/reconstruction/native"
)

// ProjectService is reachable only from the human Plan channel. Think
// cannot use this descriptor to save, decide, apply or reverify a proposal.
type ProjectService struct {
	Directory, Operation, Revision string
	// Ask runs an isolated model session for reconstruction. The host
	// supplies it. Without one, reconstruction fails before any model call.
	Ask reconstruct.Ask
}

func (s ProjectService) Exec(ctx context.Context, x run.Execute) (run.Observation, error) {
	return steps.Run(ctx, x, s.exec)
}
func (s ProjectService) exec(ctx context.Context, x run.Execute) (run.Observation, error) {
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
func (service ProjectService) invoke(ctx context.Context, root *os.Root, in io.Reader, out io.Writer) error {
	var err error
	var s project.Snapshot
	switch op := service.Operation; op {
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
	case "reverify":
		var p project.Proposal
		if err = json.NewDecoder(in).Decode(&p); err != nil {
			return err
		}
		fresh, err := reconstruct.Reverify(ctx, root, p)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(fresh)
	case "decide":
		var q struct {
			Proposal project.Proposal
			Recheck  *project.Proposal
			Action   string
		}
		if err = json.NewDecoder(in).Decode(&q); err != nil {
			return err
		}
		d, err := project.DecideReviewed(root, q.Proposal, q.Recheck, q.Action, reconstruct.ApplyBatch)
		if err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(d)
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
