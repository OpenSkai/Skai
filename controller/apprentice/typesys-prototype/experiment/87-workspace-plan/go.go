// Package workspaceplan discovers declaration slots without building the workspace.
package workspaceplan

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

type Declaration struct {
	Name, Kind, Signature, Doc, Receiver string
	Code                                 []byte
	Requirements                         []Declaration
}

type File struct {
	Package      string
	Declarations map[string]Declaration
}

func receiver(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return receiver(e.X)
	case *ast.IndexExpr:
		return receiver(e.X)
	case *ast.IndexListExpr:
		return receiver(e.X)
	case *ast.ParenExpr:
		return receiver(e.X)
	}
	return ""
}

func documentation(c *ast.CommentGroup) string {
	if c == nil {
		return ""
	}
	return strings.TrimSpace(c.Text())
}

// ParseGo uses physical offsets so //line directives cannot relocate source.
func ParseGo(data []byte) File {
	set := token.NewFileSet()
	file, err := parser.ParseFile(set, "", data, parser.ParseComments|parser.SkipObjectResolution)
	if err != nil {
		return File{}
	}
	span := func(start, end token.Pos) []byte {
		return data[set.PositionFor(start, false).Offset:set.PositionFor(end, false).Offset]
	}
	out := File{Package: file.Name.Name, Declarations: map[string]Declaration{}}
	counts := map[string]int{}
	add := func(d Declaration) {
		counts[d.Name]++
		if counts[d.Name] > 1 {
			d.Name = fmt.Sprintf("%s#%d", d.Name, counts[d.Name])
		}
		out.Declarations[d.Name] = d
	}
	for _, decl := range file.Decls {
		switch v := decl.(type) {
		case *ast.FuncDecl:
			d := Declaration{Name: v.Name.Name, Kind: "function", Doc: documentation(v.Doc), Code: span(v.Pos(), v.End())}
			if v.Recv != nil && len(v.Recv.List) > 0 {
				d.Receiver = receiver(v.Recv.List[0].Type)
				d.Name = d.Receiver + "." + d.Name
				d.Kind = "method"
			}
			end := v.End()
			if v.Body != nil {
				end = v.Body.Pos()
			}
			d.Signature = strings.TrimSpace(string(span(v.Pos(), end)))
			add(d)
		case *ast.GenDecl:
			if v.Tok != token.TYPE {
				continue
			}
			for _, spec := range v.Specs {
				t := spec.(*ast.TypeSpec)
				doc := t.Doc
				if doc == nil && !v.Lparen.IsValid() {
					doc = v.Doc
				}
				start := t.Pos()
				if !v.Lparen.IsValid() {
					start = v.Pos()
				}
				d := Declaration{Name: t.Name.Name, Kind: "type", Doc: documentation(doc), Code: span(start, t.End())}
				if iface, ok := t.Type.(*ast.InterfaceType); ok {
					d.Kind = "interface"
					for _, m := range iface.Methods.List {
						if len(m.Names) == 0 {
							continue
						}
						d.Requirements = append(d.Requirements, Declaration{Name: m.Names[0].Name, Kind: "requirement", Signature: string(span(m.Pos(), m.End())), Doc: documentation(m.Doc)})
					}
				}
				add(d)
			}
		}
	}
	return out
}
