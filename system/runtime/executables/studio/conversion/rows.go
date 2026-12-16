// Code ported from the prototype conversion chain. See service.go.
package conversion

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"skyra/system/image/studio/act"
	"skyra/system/image/studio/isolated"
	project "skyra/system/runtime/project"
)

//go:embed judge.star
var judgeSource string

func Judge(input, goal string, ask func(string, string) (string, error)) (string, error) {
	data, err := act.ModelJSON(map[string]string{"context": input, "goal": goal})
	if err != nil {
		return "", err
	}
	result, err := isolated.Run(act.Entry{Image: "judge"}, nil, isolated.Image{Name: "judge", Source: judgeSource}, string(data), isolated.Driver{Ask: ask})
	if err != nil {
		return "", err
	}
	verdict, _ := act.ValidateVerdict(result.Message, input, true)
	raw, err := json.Marshal(verdict)
	return string(raw), err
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
func (e *Service) Rows(scope, query string) (*project.Snapshot, []Row, error) {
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
		if (id == root && (!true || query == "")) || !strings.Contains(strings.ToLower(n.Name), query) {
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
		if true {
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
func (e *Service) tree(scope, query string) (string, error) {
	_, rows, err := e.Rows(scope, query)
	if err != nil {
		return "", err
	}
	p := &e.snapshot.Project
	var out any = rows
	if true {
		out = map[string]any{"tree_id": p.ID, "revision": p.Revision, "branch": e.snapshot.Branch, "head": e.snapshot.Head, "imported": e.snapshot.Base != "", "nodes": rows}
	}
	data, err := json.Marshal(out)
	return string(data), err
}
