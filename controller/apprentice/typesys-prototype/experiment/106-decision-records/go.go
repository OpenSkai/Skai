package decisions

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	project "skyra/typesys-prototype/experiment/86-living-tree"
	selective "skyra/typesys-prototype/experiment/88-selective-context"
)

type finding struct {
	Path      string   `json:"path"`
	Line      int      `json:"line"`
	Enclosing string   `json:"enclosing"`
	Call      string   `json:"call"`
	Import    string   `json:"import,omitempty"`
	Code      string   `json:"code"`
	Possible  bool     `json:"possible,omitempty"`
	Via       []string `json:"via,omitempty"`
}

func base(x ast.Expr) ast.Expr {
	switch v := x.(type) {
	case *ast.IndexExpr:
		return base(v.X)
	case *ast.IndexListExpr:
		return base(v.X)
	case *ast.ParenExpr:
		return base(v.X)
	case *ast.StarExpr:
		return base(v.X)
	}
	return x
}

func modulePath(root *os.Root, p *project.Project, rows []selective.Row, dir string) string {
	mods := map[string]string{}
	for _, r := range rows {
		if r.Kind == "file" && filepath.Base(r.Path) == "go.mod" {
			mods[filepath.Dir(r.Path)] = r.ID
		}
	}
	for d := dir; ; d = filepath.Dir(d) {
		if id := mods[d]; id != "" {
			src, err := project.VerifiedSource(root, p.Implementations[p.Nodes[id].Implementation], "")
			if err != nil {
				return ""
			}
			for _, line := range strings.Split(src, "\n") {
				f := strings.Fields(line)
				if len(f) >= 2 && f[0] == "module" {
					rel, _ := filepath.Rel(d, dir)
					return filepath.ToSlash(filepath.Join(strings.Trim(f[1], "\""), rel))
				}
			}
			return ""
		}
		if d == "." || filepath.Dir(d) == d {
			return ""
		}
	}
}

func investigate(root *os.Root, s *project.Snapshot, rows []selective.Row, target selective.Row, op string) ([]finding, []string, error) {
	p := &s.Project
	impl := func(id string) project.Implementation { return p.Implementations[p.Nodes[id].Implementation] }
	symbol := impl(target.ID).Symbol
	if (target.Kind != "function" && target.Kind != "method") || symbol == "" {
		return nil, nil, fmt.Errorf("select a Go function or method")
	}
	dir := filepath.Dir(target.Path)
	pkg, importPath := "", ""
	for _, r := range rows {
		if r.Kind == "file" && impl(r.ID).Symbol == "" && r.Path == target.Path {
			pkg = p.Nodes[r.Parent].Name
		}
	}
	if pkg == "" {
		return nil, nil, fmt.Errorf("target file unavailable")
	}
	_, name, method := strings.Cut(symbol, ".")
	if !method {
		name = symbol
	}
	if ast.IsExported(name) {
		importPath = modulePath(root, p, rows, dir)
	}
	hits := []finding{}
	skipped := []string{}
	var local []finding
	found := false
	for _, r := range rows {
		if r.Kind != "file" || impl(r.ID).Symbol != "" || r.Missing || !strings.HasSuffix(r.Path, ".go") {
			continue
		}
		same := filepath.Dir(r.Path) == dir && p.Nodes[r.Parent].Name == pkg
		if op == "dependencies" && r.Path != target.Path || !same && !ast.IsExported(name) {
			continue
		}
		src, err := project.VerifiedSource(root, impl(r.ID), "")
		if err != nil {
			if r.Path == target.Path {
				return nil, nil, err
			}
			skipped = append(skipped, r.Path)
			continue
		}
		fs := token.NewFileSet()
		file, err := parser.ParseFile(fs, r.Path, src, 0)
		if err != nil && r.Path == target.Path {
			return nil, nil, err
		}
		if err != nil {
			skipped = append(skipped, r.Path)
			continue
		}
		lines := strings.Split(src, "\n")
		imports := map[string]string{}
		for _, im := range file.Imports {
			path, _ := strconv.Unquote(im.Path.Value)
			alias := filepath.Base(path)
			if path == importPath {
				alias = pkg
			}
			if im.Name != nil {
				alias = im.Name.Name
			}
			imports[alias] = path
		}
		for _, decl := range file.Decls {
			owner := "<package>"
			if fn, ok := decl.(*ast.FuncDecl); ok {
				owner = fn.Name.Name
				if fn.Recv != nil && len(fn.Recv.List) > 0 {
					if typ, ok := base(fn.Recv.List[0].Type).(*ast.Ident); ok {
						owner = typ.Name + "." + owner
					}
				}
			}
			selected := r.Path == target.Path && owner == symbol
			found = found || selected
			if op == "dependencies" && !selected {
				continue
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				line := fs.PositionFor(call.Pos(), false).Line
				f := finding{Path: r.Path, Line: line, Enclosing: owner, Code: strings.TrimSpace(lines[line-1])}
				direct := false
				switch fun := base(call.Fun).(type) {
				case *ast.Ident:
					f.Call = fun.Name
					if same && (fun.Obj == nil || fun.Obj.Kind == ast.Fun) {
						direct = !method && fun.Name == name
						if op == "tests" {
							local = append(local, f)
						}
					}
				case *ast.SelectorExpr:
					f.Call = fun.Sel.Name
					if x, ok := fun.X.(*ast.Ident); ok && x.Obj == nil {
						f.Import = imports[x.Name]
					}
					f.Possible = f.Import == ""
					direct = f.Call == name && (method && f.Possible || !method && importPath != "" && f.Import == importPath)
				default:
					return true
				}
				if op == "dependencies" || direct && (op == "callers" || strings.HasSuffix(f.Path, "_test.go")) {
					hits = append(hits, f)
				}
				return true
			})
		}
	}
	if !found {
		return nil, nil, fmt.Errorf("Go declaration unavailable, refresh the project")
	}
	if op == "tests" && !method {
		// Trace one shortest path per same-package helper, including test helpers.
		paths := map[string][]string{name: {name}}
		queue := []string{name}
		for len(queue) > 0 {
			current := queue[0]
			queue = queue[1:]
			for _, f := range local {
				if f.Call != current {
					continue
				}
				if current != name && strings.HasSuffix(f.Path, "_test.go") {
					f.Via = paths[current]
					hits = append(hits, f)
				}
				if _, seen := paths[f.Enclosing]; !seen {
					paths[f.Enclosing] = append([]string{f.Enclosing}, paths[current]...)
					queue = append(queue, f.Enclosing)
				}
			}
		}
	}
	return hits, skipped, nil
}
