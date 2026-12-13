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
	gobuild "go/build"
	"go/format"
	"go/parser"
	"go/token"
	"go/types"
	"io"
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

// A candidate follows its slot on the same branch. Test evidence, builds
// and source edits still refer to the exact checked-out inputs.
func (q Request) Reusable(s *project.Snapshot) bool {
	n, ok := s.Project.Nodes[q.Node]
	return ok && s.Base != "" && !s.Historical && s.Project.ID == q.TreeID && n.Revision == q.Revision && s.Branch == q.Branch && (s.Branch != "" || s.Head == q.Head)
}

type Report struct {
	differences  []Counterexample
	complete     bool
	CandidateSHA string `json:"candidate_sha256"`
	Head         string `json:"head"`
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
	compatibility bool
	priorInputs   []string
	challenge     Challenge
	review        Review
	contract
	path, name, pkg    string
	data               []byte
	start, params, end int
	imports            []string
	originalImports    []string
}

func digest(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

// Eligible uses the same validation as generation, without invoking a model,
// compiler or writing any files.
func Eligible(r *os.Root, s *project.Snapshot, id string) bool {
	return IneligibleReason(r, s, id) == ""
}

// IneligibleReason reports the first blocker. Review provenance is advisory.
func IneligibleReason(r *os.Root, s *project.Snapshot, id string) string {
	reason, _ := Eligibility(r, s, id)
	return reason
}

const shapeReason = "expected a non-generic function with one string input and an int, bool or string result"

func classify(err error) (string, string) {
	detail := strings.TrimPrefix(err.Error(), "unsupported original function: ")
	if detail == shapeReason {
		return shapeReason, ""
	}
	var issue types.Error
	if errors.As(err, &issue) {
		if name, ok := strings.CutPrefix(issue.Msg, "undefined: "); ok {
			pkg, _, qualified := strings.Cut(name, ".")
			if qualified {
				for path := range interfaces {
					if filepath.Base(path) == pkg {
						return "unsupported standard library: " + name, detail
					}
				}
			}
			return "external dependency: " + name, detail
		}
		return "unsupported Go expression", detail
	}
	return detail, ""
}

// Eligibility separates stable summary labels from compiler diagnostics.
func Eligibility(r *os.Root, s *project.Snapshot, id string) (string, string) {
	n, ok := s.Project.Nodes[id]
	if !ok {
		return "unknown node", ""
	}
	if s.Base == "" {
		return "import project first", ""
	}
	if n.Kind == "method" {
		return "method requires receiver support", ""
	}
	if n.Kind != "function" {
		if n.Kind == "" {
			return "not a Go function", ""
		}
		return n.Kind + " is not a standalone function", ""
	}
	i := s.Project.Implementations[n.Implementation]
	if n.Absent || i.Missing || i.Path == "" || n.Imported != n.Implementation {
		return "missing imported implementation", ""
	}
	if strings.HasSuffix(i.Path, "_test.go") {
		return "test file", ""
	}
	if err := checkBuild(r, i.Path); err != nil {
		return err.Error(), ""
	}
	if n.Intent == "" {
		return "no saved intent", ""
	}
	if !strings.Contains(n.Signature, "string") {
		return shapeReason, ""
	}
	_, err := resolveSnapshot(r, s, Request{TreeID: s.Project.ID, Node: id, Revision: n.Revision, Branch: s.Branch, Head: s.Head})
	if err != nil {
		return classify(err)
	}
	return "", ""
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
	if err := checkBuild(r, i.Path); err != nil {
		return t, err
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
	t.allowImports(f)
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != t.name || fn.Body == nil {
			continue
		}
		t.start = fs.PositionFor(fn.Pos(), false).Offset
		t.params = fs.PositionFor(fn.Type.Params.Pos(), false).Offset
		t.end = fs.PositionFor(fn.End(), false).Offset
		if digest(t.data[t.start:t.end]) != i.Digest {
			return t, errors.New("implementation changed during scan")
		}
		if _, err = t.check(string(t.data[t.start:t.end]), &t.originalImports); err != nil {
			return t, fmt.Errorf("unsupported original function: %w", err)
		}
		return t, nil
	}
	return t, errors.New("declaration unavailable")
}

// Type check in a package containing no workspace symbols. The verifier runs
// the result separately in a copy of the actual module.
func (t target) validate(src string) (string, error) { return t.check(src, nil) }
func (t target) check(src string, used *[]string) (string, error) {
	fs := token.NewFileSet()
	prefix := "package leaf\n"
	for _, pkg := range t.imports {
		prefix += "import \"" + pkg + "\"\n"
	}
	raw := prefix + src
	f, err := parser.ParseFile(fs, "leaf.go", raw, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return "", err
	}
	if len(f.Decls) != len(t.imports)+1 {
		return "", errors.New("expected one function")
	}
	fn, ok := f.Decls[len(t.imports)].(*ast.FuncDecl)
	if !ok || fn.Recv != nil || fn.Body == nil || fn.Type.TypeParams != nil || fn.Type.Params.NumFields() != 1 || fn.Type.Results.NumFields() != 1 {
		return "", errors.New(shapeReason)
	}
	in, _ := fn.Type.Params.List[0].Type.(*ast.Ident)
	out, _ := fn.Type.Results.List[0].Type.(*ast.Ident)
	if in == nil || in.Name != "string" || out == nil || (out.Name != "int" && out.Name != "bool" && out.Name != "string") {
		return "", errors.New(shapeReason)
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
		}
		return !invalid
	})
	if invalid {
		return "", errors.New("expected a pure leaf without recursion, concurrency or side effects")
	}
	cfg := types.Config{Importer: leafImporter{}, DisableUnusedImportCheck: true}
	info := types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	if _, err := cfg.Check("leaf", fs, []*ast.File{f}, &info); err != nil {
		return "", err
	}
	for _, obj := range info.Uses {
		if obj == info.Defs[fn.Name] {
			return "", errors.New("expected a pure leaf without recursion, concurrency or side effects")
		}
	}
	if used != nil {
		seen := map[string]bool{}
		for _, obj := range info.Uses {
			if name, ok := obj.(*types.PkgName); ok {
				seen[name.Imported().Path()] = true
			}
		}
		for _, pkg := range t.imports {
			if seen[pkg] {
				*used = append(*used, pkg)
			}
		}
	}
	var b bytes.Buffer
	if err := format.Node(&b, fs, fn); err != nil {
		return "", err
	}
	return b.String(), nil
}

type Ask func(string, string) (string, error)

func generate(ctx context.Context, c contract, ask Ask) (string, error) {
	return isolatedAct(ctx, image, "candidate.go", c.Intent, c, ask)
}

// Each call owns a new session and directory. The trusted image chooses
// the only output path. No model response becomes a Starlark program.
func isolatedAct(ctx context.Context, source, output, goal string, input any, ask Ask) (string, error) {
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
	n := node.Node{Image: "act", Goal: goal, Directory: dir, Results: []string{output}, Executables: []string{"write"}}
	core, err := images.Boot(n, images.Image{Name: "act", Source: source}, "write")
	if err != nil {
		return "", err
	}
	shell, err := writes.OpenAt(nil, n)
	if err != nil {
		return "", err
	}
	defer shell.Close()
	payload, err := json.Marshal(input)
	if err != nil {
		return "", err
	}
	result, err := core.Run(string(payload), images.Driver{Ask: ask, Exec: shell.Exec})
	if err != nil {
		return "", err
	}
	if result.End == nil || result.End.Refusal != nil {
		return "", fmt.Errorf("Act could not write %s", output)
	}
	data, err := os.ReadFile(filepath.Join(dir, output))
	return string(data), err
}

// Use the host Go toolchain's filename and build-tag rules without running
// workspace commands or following paths outside the project.
func checkBuild(root *os.Root, file string) error {
	ctx := gobuild.Default
	ctx.OpenFile = func(path string) (io.ReadCloser, error) { return root.Open(path) }
	ok, err := ctx.MatchFile(filepath.Dir(file), filepath.Base(file))
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("excluded by Go build constraints for %s/%s", ctx.GOOS, ctx.GOARCH)
	}
	return nil
}
