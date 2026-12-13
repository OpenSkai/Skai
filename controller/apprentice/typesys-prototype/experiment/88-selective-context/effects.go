package selective

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"skyra/typesys-prototype/act"
	"skyra/typesys-prototype/drive"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	"skyra/typesys-prototype/experiment/node"
)

//go:embed judge.star
var judgeSource string

func Judge(input, goal string, ask func(string, string) (string, error)) (string, error) {
	judge, err := images.Boot(node.Node{Image: "judge"}, images.Image{Name: "judge", Source: judgeSource})
	if err != nil {
		return "", err
	}
	data, err := act.ModelJSON(map[string]string{"context": input, "goal": goal})
	if err != nil {
		return "", err
	}
	result, err := judge.Run(string(data), images.Driver{Ask: ask})
	if err != nil {
		return "", err
	}
	verdict, _ := act.ValidateVerdict(result.Message, input, true)
	raw, err := json.Marshal(verdict)
	return string(raw), err
}

func Isolated(ctx context.Context, model *drive.ClaudeModel) func(string, string) (string, error) {
	return func(system, input string) (string, error) {
		if model == nil {
			return "", fmt.Errorf("judge unavailable")
		}
		dir, err := os.MkdirTemp("", "skyra-judge-")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(dir)
		session := drive.ClaudeSession{Model: model, Dir: dir}
		turn, cancel := context.WithTimeout(ctx, 5*time.Minute)
		defer cancel()
		return session.Ask(turn, system, input)
	}
}

// Effects belongs to a single live turn. Replay supplies the recorded observations.
type Effects struct {
	Node      node.Node
	Ask       func(string, string) (string, error)
	Versioned bool
	snapshot  *project.Snapshot
}

func (e *Effects) Exec(req node.Exec) node.Observation {
	var output string
	var err error
	switch {
	case len(req.Argv) == 4 && req.Argv[0] == "judge" && req.FlagCount == 0:
		output, err = Judge(req.Argv[3], req.Argv[2], e.Ask)
	case len(req.Argv) == 3 && req.Argv[0] == "tree" && req.FlagCount == 0 && slices.Contains(e.Node.Executables, "ls") && slices.Contains(e.Node.Executables, "cat"):
		output, err = e.tree(req.Argv[1], req.Argv[2])
	default:
		err = fmt.Errorf("invalid or ungranted Think effect")
	}
	if err != nil {
		return node.Observation{Exit: 1, Stderr: err.Error()}
	}
	return node.Observation{Stdout: output, Origin: e.Node.Directory}
}

type Row struct {
	Revision     string `json:"revision,omitempty"`
	IntentSource string `json:"intent_source,omitempty"`
	ID           string `json:"id"`
	Parent       string `json:"parent"`
	Name         string `json:"name"`
	Path         string `json:"path"`
	Kind         string `json:"kind"`
	Intent       string `json:"intent"`
	Signature    string `json:"signature"`
	Missing      bool   `json:"missing"`
}

// Rows uses the same immutable per-turn project for all read-only views.
func (e *Effects) Rows(scope, query string) (*project.Snapshot, []Row, error) {
	if !filepath.IsLocal(scope) {
		return nil, nil, fmt.Errorf("focus outside workspace")
	}
	if e.snapshot == nil {
		root, err := os.OpenRoot(e.Node.Directory)
		if err != nil {
			return nil, nil, err
		}
		defer root.Close()
		s, err := project.Scan(root)
		if err != nil {
			return nil, nil, err
		}
		e.snapshot = &s
	}
	p := &e.snapshot.Project
	children := map[string][]string{}
	root := ""
	for id, n := range p.Nodes {
		children[n.Parent] = append(children[n.Parent], id)
		if n.Directory == filepath.Clean(scope) {
			root = id
		}
	}
	if root == "" {
		return nil, nil, fmt.Errorf("unknown project directory %q", scope)
	}
	rows := []Row{}
	query = strings.ToLower(query)
	queue := []string{root}
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		n := p.Nodes[id]
		ids := children[id]
		sort.Slice(ids, func(i, j int) bool {
			a, b := p.Nodes[ids[i]], p.Nodes[ids[j]]
			if a.Name == b.Name {
				return ids[i] < ids[j]
			}
			return a.Name < b.Name
		})
		queue = append(queue, ids...)
		if (id == root && (!e.Versioned || query == "")) || !strings.Contains(strings.ToLower(n.Name), query) {
			continue
		}
		impl := p.Implementations[n.Implementation]
		path, kind := impl.Path, n.Kind
		switch {
		case n.Directory != "":
			path = n.Directory
			kind = "directory"
		case kind == "package":
			path = p.Nodes[n.Parent].Directory
		case kind == "requirement" && path == "":
			path = p.Implementations[p.Nodes[n.Parent].Implementation].Path
		case kind == "" && path != "":
			kind = "file"
		case kind == "":
			kind = "slot"
		}
		missing := impl.Missing || (n.Implementation == "" && kind != "package" && kind != "directory")
		item := Row{ID: id, Parent: n.Parent, Name: n.Name, Path: path, Kind: kind, Intent: p.Intents[n.Intent], Signature: n.Signature, Missing: missing}
		if e.Versioned {
			item.Revision = n.Revision
			item.IntentSource = n.IntentSource
			if item.IntentSource == "" {
				item.IntentSource = "unknown"
			}
		}
		rows = append(rows, item)
	}
	return e.snapshot, rows, nil
}
func (e *Effects) tree(scope, query string) (string, error) {
	_, rows, err := e.Rows(scope, query)
	if err != nil {
		return "", err
	}
	p := &e.snapshot.Project
	var out any = rows
	if e.Versioned {
		out = map[string]any{"tree_id": p.ID, "revision": p.Revision, "branch": e.snapshot.Branch, "head": e.snapshot.Head, "imported": e.snapshot.Base != "", "nodes": rows}
	}
	data, err := json.Marshal(out)
	return string(data), err
}
