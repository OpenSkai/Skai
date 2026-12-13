package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	project "skyra/typesys-prototype/experiment/86-living-tree"
	reconstruct "skyra/typesys-prototype/experiment/92-reconstruction"
)

func run() error {
	if len(os.Args) < 3 {
		return fmt.Errorf("usage: skyra-project scan|import|show|save|intent|source|reconstruct|verify|build|apply DIRECTORY [REVISION]")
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
