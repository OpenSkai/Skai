package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruct "skyra/typesys-prototype/experiment/92-reconstruction"
)

func run() error {
	if len(os.Args) < 3 {
		return fmt.Errorf("usage: skyra-project scan|import|show|save|intent|decide|reverify|source|candidates|reconstruct|verify|build|apply DIRECTORY [REVISION]")
	}
	path, err := filepath.Abs(os.Args[2])
	if err != nil {
		return err
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close()
	var s project.Snapshot
	switch op := os.Args[1]; op {
	case "reconstruct", "verify", "build", "apply":
		var q reconstruct.Request
		if err = json.NewDecoder(os.Stdin).Decode(&q); err != nil {
			return err
		}
		result, err := reconstruct.Run(context.Background(), root, op, q, nil)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(result)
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
		return json.NewEncoder(os.Stdout).Encode(struct {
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
		if len(os.Args) > 3 {
			ref = os.Args[3]
		}
		s, err = project.Show(root, ref)
	case "source":
		var i project.Implementation
		if err = json.NewDecoder(os.Stdin).Decode(&i); err != nil {
			return err
		}
		ref := ""
		if len(os.Args) > 3 {
			ref = os.Args[3]
		}
		text, err := project.Source(root, i, ref)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(text)
	case "reverify":
		var p project.Proposal
		if err = json.NewDecoder(os.Stdin).Decode(&p); err != nil {
			return err
		}
		fresh, err := reconstruct.Reverify(context.Background(), root, p)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(fresh)
	case "decide":
		var q struct {
			Proposal project.Proposal
			Recheck  *project.Proposal
			Action   string
		}
		if err = json.NewDecoder(os.Stdin).Decode(&q); err != nil {
			return err
		}
		d, err := project.DecideReviewed(root, q.Proposal, q.Recheck, q.Action, reconstruct.ApplyBatch)
		if err != nil {
			return err
		}
		return json.NewEncoder(os.Stdout).Encode(d)
	case "intent":
		var edit project.IntentEdit
		if err = json.NewDecoder(os.Stdin).Decode(&edit); err != nil {
			return err
		}
		s, err = project.ApplyIntent(root, edit)
	case "save":
		var req struct {
			Snapshot          project.Snapshot
			Node, Goal, Child string
		}
		if err = json.NewDecoder(os.Stdin).Decode(&req); err != nil {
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
	return json.NewEncoder(os.Stdout).Encode(s)
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
