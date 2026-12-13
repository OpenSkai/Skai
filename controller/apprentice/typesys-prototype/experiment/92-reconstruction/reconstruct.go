// Package reconstruction handles review of a single string-input Go leaf.
package reconstruction

import (
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
	"time"

	"skyra/typesys-prototype/drive"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	writes "skyra/typesys-prototype/experiment/85-first-writes"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	"skyra/typesys-prototype/experiment/node"
)

//go:embed act.star
var image string

type Request struct {
	TreeID, Node, Revision, Branch, Head string
	Candidate, Verified                  string
}
type Report struct {
	Review
	Samples        *Samples        `json:"samples,omitempty"`
	Counterexample *Counterexample `json:"counterexample,omitempty"`
	Candidate      string          `json:"candidate"`
	Checks         []Check         `json:"checks"`
	Verified       string          `json:"verified"`
	Binary         string          `json:"binary"`
	Version        string          `json:"version"`
}
type Check struct {
	Name   string `json:"name"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

type contract struct {
	Intent, Signature string
	Dependencies      []string
}
type target struct {
	review Review
	contract
	path, name, pkg    string
	data               []byte
	start, params, end int
	usesStrings        bool
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

var dependencies = []string{
	"Count(string, string) int",
	"HasPrefix(string, string) bool", "HasSuffix(string, string) bool",
	"Contains(string, string) bool", "Index(string, string) int", "LastIndex(string, string) int",
	"TrimSpace(string) string", "ToLower(string) string", "ToUpper(string) string",
}

func resolve(r *os.Root, q Request) (target, error) {
	var t target
	s, err := project.Scan(r)
	if err != nil {
		return t, err
	}
	return resolveSnapshot(r, &s, q)
}

// Eligible uses the same validation as generation, without invoking a model,
// compiler or writing any files.
func Eligible(r *os.Root, s *project.Snapshot, id string) bool {
	return IneligibleReason(r, s, id) == ""
}

// IneligibleReason reports the first blocker. Review provenance is advisory.
func IneligibleReason(r *os.Root, s *project.Snapshot, id string) string {
	n, ok := s.Project.Nodes[id]
	if !ok {
		return "unknown node"
	}
	if s.Base == "" {
		return "import project first"
	}
	if n.Kind == "method" {
		return "method requires receiver support"
	}
	if n.Kind != "function" {
		if n.Kind == "" {
			return "not a Go function"
		}
		return n.Kind + " is not a standalone function"
	}
	i := s.Project.Implementations[n.Implementation]
	if n.Absent || i.Missing || i.Path == "" || n.Imported != n.Implementation {
		return "missing imported implementation"
	}
	if strings.HasSuffix(i.Path, "_test.go") {
		return "test file"
	}
	if n.Intent == "" {
		return "no saved intent"
	}
	if !strings.Contains(n.Signature, "string") {
		return "expected one string input and an int, bool or string result"
	}
	_, err := resolveSnapshot(r, s, Request{TreeID: s.Project.ID, Node: id, Revision: n.Revision, Branch: s.Branch, Head: s.Head})
	if err != nil {
		return strings.TrimPrefix(err.Error(), "unsupported original function: ")
	}
	return ""
}

func resolveSnapshot(r *os.Root, s *project.Snapshot, q Request) (target, error) {
	var t target
	var err error
	n, ok := s.Project.Nodes[q.Node]
	if !ok || s.Base == "" || s.Project.ID != q.TreeID || s.Head != q.Head || s.Branch != q.Branch || n.Revision != q.Revision {
		return t, errors.New("project or node changed, reload Plan and review again")
	}
	i := s.Project.Implementations[n.Implementation]
	if n.Kind != "function" || n.Absent || i.Missing || n.Imported != n.Implementation || n.Intent == "" || !strings.HasSuffix(i.Path, ".go") || strings.HasSuffix(i.Path, "_test.go") {
		return t, errors.New("select an imported Go function with a saved intent and implementation")
	}
	t.path = i.Path
	t.data, err = r.ReadFile(i.Path)
	if err != nil {
		return t, err
	}
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, i.Path, t.data, parser.SkipObjectResolution)
	if err != nil {
		return t, err
	}
	t.pkg = f.Name.Name
	t.name = i.Symbol
	t.Intent = s.Project.Intents[n.Intent]
	t.review = IntentReview(n.IntentSource)
	t.Signature = n.Signature
	for _, imp := range f.Imports {
		if imp.Name == nil && imp.Path.Value == "\"strings\"" {
			for _, d := range dependencies {
				t.Dependencies = append(t.Dependencies, "strings."+d)
			}
		}
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != t.name || fn.Body == nil {
			continue
		}
		t.start = fs.PositionFor(fn.Pos(), false).Offset
		t.params = fs.PositionFor(fn.Type.Params.Pos(), false).Offset
		ast.Inspect(fn, func(v ast.Node) bool {
			if x, ok := v.(*ast.SelectorExpr); ok {
				if id, ok := x.X.(*ast.Ident); ok && id.Name == "strings" {
					t.usesStrings = true
				}
			}
			return true
		})
		t.end = fs.PositionFor(fn.End(), false).Offset
		if digest(t.data[t.start:t.end]) != i.Digest {
			return t, errors.New("implementation changed during scan")
		}
		if _, err = t.validate(string(t.data[t.start:t.end])); err != nil {
			return t, fmt.Errorf("unsupported original function: %w", err)
		}
		return t, nil
	}
	return t, errors.New("declaration unavailable")
}

// Type check in a package containing no workspace symbols. The verifier runs
// the result separately in a copy of the actual module.
func (t target) validate(src string) (string, error) {
	fs := token.NewFileSet()
	const prefix = "package leaf\n"
	raw := prefix + src
	f, err := parser.ParseFile(fs, "leaf.go", raw, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return "", err
	}
	if len(f.Decls) != 1 {
		return "", errors.New("expected one function")
	}
	fn, ok := f.Decls[0].(*ast.FuncDecl)
	if !ok || fn.Recv != nil || fn.Body == nil || fn.Type.TypeParams != nil || fn.Type.Params.NumFields() != 1 || fn.Type.Results.NumFields() != 1 {
		return "", errors.New("expected a non-generic function of one string returning int, bool or string")
	}
	in, _ := fn.Type.Params.List[0].Type.(*ast.Ident)
	out, _ := fn.Type.Results.List[0].Type.(*ast.Ident)
	if in == nil || in.Name != "string" || out == nil || (out.Name != "int" && out.Name != "bool" && out.Name != "string") {
		return "", errors.New("expected string input and int, bool or string output")
	}
	offset := func(p token.Pos) int { return fs.PositionFor(p, false).Offset }
	if strings.TrimSpace(raw[offset(fn.Pos()):offset(fn.Body.Pos())]) != t.Signature {
		return "", errors.New("the signature changed")
	}
	for _, group := range f.Comments {
		for _, c := range group.List {
			if strings.HasPrefix(c.Text, "//go:") || strings.HasPrefix(c.Text, "//line") || strings.HasPrefix(c.Text, "/*line") {
				return "", errors.New("source directives are unavailable")
			}
		}
	}
	var invalid bool
	ast.Inspect(fn, func(x ast.Node) bool {
		switch v := x.(type) {
		case *ast.GoStmt, *ast.DeferStmt, *ast.ChanType, *ast.FuncLit:
			invalid = true
		case *ast.Ident:
			switch v.Name {
			case "panic", "recover", "print", "println":
				invalid = true
			}
			if v != fn.Name && v.Name == fn.Name.Name {
				invalid = true
			}
		}
		return !invalid
	})
	if invalid {
		return "", errors.New("expected a pure leaf without recursion, concurrency or side effects")
	}
	files := []*ast.File{f}
	if len(t.Dependencies) > 0 {
		dep, err := parser.ParseFile(fs, "deps.go", prefix+"var strings interface{"+strings.Join(dependencies, ";")+"}", parser.SkipObjectResolution)
		if err != nil {
			return "", err
		}
		files = append(files, dep)
	}
	if _, err := new(types.Config).Check("leaf", fs, files, nil); err != nil {
		return "", err
	}
	var b bytes.Buffer
	if err := format.Node(&b, fs, fn); err != nil {
		return "", err
	}
	return b.String(), nil
}

type Ask func(string, string) (string, error)

func generate(ctx context.Context, c contract, ask Ask) (string, error) {
	dir, err := os.MkdirTemp("", "skyra-reconstruct-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	if ask == nil {
		provider := drive.ClaudeSession{Model: drive.NewClaudeModel(), Dir: dir}
		ask = func(system, input string) (string, error) {
			turn, cancel := context.WithTimeout(ctx, 5*time.Minute)
			defer cancel()
			return provider.Ask(turn, system, input)
		}
	}
	n := node.Node{Image: "act", Goal: c.Intent, Directory: dir, Results: []string{"candidate.go"}, Executables: []string{"write"}}
	core, err := images.Boot(n, images.Image{Name: "act", Source: image}, "write")
	if err != nil {
		return "", err
	}
	shell, err := writes.OpenAt(nil, n)
	if err != nil {
		return "", err
	}
	defer shell.Close()
	payload, _ := json.Marshal(c)
	result, err := core.Run(string(payload), images.Driver{Ask: ask, Exec: shell.Exec})
	if err != nil {
		return "", err
	}
	if result.End == nil || result.End.Refusal != nil {
		return "", errors.New("Act could not write the candidate")
	}
	data, err := os.ReadFile(filepath.Join(dir, "candidate.go"))
	return string(data), err
}
