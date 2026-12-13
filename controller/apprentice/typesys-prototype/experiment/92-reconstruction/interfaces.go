package reconstruction

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"strconv"
	"strings"
)

// Only declarations from these packages are visible to a leaf. Generate Act's
// contract and the type checker's packages from the same small interfaces.
var interfaces = map[string][]string{
	"strings": {
		"func Count(string, string) int",
		"func HasPrefix(string, string) bool",
		"func HasSuffix(string, string) bool",
		"func Contains(string, string) bool",
		"func Index(string, string) int",
		"func LastIndex(string, string) int",
		"func TrimSpace(string) string",
		"func ToLower(string) string",
		"func ToUpper(string) string",
		"func Split(string, string) []string",
		"func SplitN(string, string, int) []string",
		"func Fields(string) []string",
		"func Cut(string, string) (string, string, bool)",
		"func CutPrefix(string, string) (string, bool)",
		"func CutSuffix(string, string) (string, bool)",
		"func TrimPrefix(string, string) string",
		"func TrimSuffix(string, string) string",
		"func Replace(string, string, string, int) string",
		"func ReplaceAll(string, string, string) string",
		"func Repeat(string, int) string",
		"func Join([]string, string) string",
		"type Builder struct{}",
		"func (*Builder) WriteString(string) (int, error)",
		"func (*Builder) WriteByte(byte) error",
		"func (*Builder) WriteRune(rune) (int, error)",
		"func (*Builder) Write([]byte) (int,error)",
		"func (*Builder) Grow(int)",
		"func (*Builder) Len() int",
		"func (*Builder) Reset()",
		"func (*Builder) String() string",
	},
	"path/filepath": {"func Ext(string) string",
		"func Clean(string) string",
		"func IsLocal(string) bool",
		"func IsAbs(string) bool",
		"func Base(string) string",
		"func Dir(string) string",
		"func Join(...string) string",
		"func Split(string) (string,string)",
		"func ToSlash(string) string",
		"func FromSlash(string) string"},
	"unicode": {"func IsPrint(rune) bool",
		"func IsSpace(rune) bool",
		"func IsLetter(rune) bool",
		"func IsDigit(rune) bool",
		"func IsControl(rune) bool"},
	"slices": {"func Contains[S ~[]E, E comparable](S,E) bool",
		"func Index[S ~[]E, E comparable](S,E) int"},
}

type leafImporter struct{}

func (leafImporter) Import(pkg string) (*types.Package, error) {
	decls, ok := interfaces[pkg]
	if !ok {
		return nil, fmt.Errorf("unsupported package %s", pkg)
	}
	fs := token.NewFileSet()
	f, err := parser.ParseFile(fs, "interface.go", "package "+path.Base(pkg)+"\n"+strings.Join(decls, "\n"), parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	// Generic functions require a body even in declaration-only packages.
	for _, decl := range f.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Type.TypeParams != nil {
			fn.Body = &ast.BlockStmt{Lbrace: fn.End(), Rbrace: fn.End()}
		}
	}
	cfg := types.Config{IgnoreFuncBodies: true}
	return cfg.Check(pkg, fs, []*ast.File{f}, nil)
}

func (t *target) allowImports(f *ast.File) {
	for _, imp := range f.Imports {
		pkg, err := strconv.Unquote(imp.Path.Value)
		if err != nil || imp.Name != nil || interfaces[pkg] == nil {
			continue
		}
		t.imports = append(t.imports, pkg)
		for _, decl := range interfaces[pkg] {
			name := path.Base(pkg)
			switch {
			case strings.HasPrefix(decl, "type "):
				decl = "type " + name + "." + strings.TrimPrefix(decl, "type ")
			case strings.HasPrefix(decl, "func (*"):
				decl = strings.Replace(decl, "(*", "(*"+name+".", 1)
			default:
				decl = name + "." + strings.TrimPrefix(decl, "func ")
			}
			t.Dependencies = append(t.Dependencies, decl)
		}
	}
}
