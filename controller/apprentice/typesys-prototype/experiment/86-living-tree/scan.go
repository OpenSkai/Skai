package project

import (
	"bytes"

	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	plan "skyra/typesys-prototype/experiment/87-workspace-plan"
	"slices"
	"strings"
)

func excluded(path string) bool {
	names := []string{".git", ".skyra", ".build", ".venv", "node_modules", "__pycache__", ".ds_store", ".env"}
	for _, seg := range strings.Split(filepath.ToSlash(path), "/") {
		if slices.Contains(names, strings.ToLower(seg)) {
			return true
		}
	}
	return false
}

func files(root *os.Root, gitRepo bool) ([]string, error) {
	var paths []string
	if gitRepo {
		data, err := git(root, "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", ".")
		if err != nil {
			return nil, err
		}
		for _, path := range strings.Split(string(data), "\x00") {
			if local(path) {
				paths = append(paths, path)
			}
		}
	} else {
		err := fs.WalkDir(root.FS(), ".", func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if excluded(path) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if d.Type().IsRegular() {
				paths = append(paths, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	slices.Sort(paths)
	return slices.Compact(paths), nil
}

type location struct{ path, symbol string }

type discovery struct {
	hashes  map[location]string
	goFiles map[string]plan.File
}

func discover(root *os.Root, repo bool) (*discovery, error) {
	paths, err := files(root, repo)
	if err != nil {
		return nil, err
	}
	found := map[location]string{}
	goFiles := map[string]plan.File{}
	for _, path := range paths {
		info, err := root.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		f, err := root.Open(path)
		if err != nil {
			return nil, err
		}
		hash := sha256.New()
		var buf bytes.Buffer
		var dst io.Writer = hash
		if strings.HasSuffix(path, ".go") {
			dst = io.MultiWriter(hash, &buf)
		}
		_, err = io.Copy(dst, f)
		f.Close()
		if err != nil {
			return nil, err
		}
		found[location{path, ""}] = fmt.Sprintf("%x", hash.Sum(nil))
		if buf.Len() > 0 {
			file := plan.ParseGo(buf.Bytes())
			goFiles[path] = file
			for symbol, decl := range file.Declarations {
				found[location{path, symbol}] = digest(decl.Code)
			}
		}
	}
	return &discovery{found, goFiles}, nil
}

func (p Project) refresh(scan *discovery) {
	found := scan.hashes
	dirs := map[string]string{}
	for id, n := range p.Nodes {
		if n.Directory != "" {
			dirs[n.Directory] = id
		}
	}
	var directory func(string) string
	directory = func(path string) string {
		if id := dirs[path]; id != "" {
			return id
		}
		parent := directory(filepath.Dir(path))
		id := p.discoveredSlot(parent, filepath.Base(path), "directory", path)
		n := p.Nodes[id]
		n.Directory = path
		p.Nodes[id] = n
		dirs[path] = id
		return id
	}
	// Match locations first. Only infer moves for an unambiguous pair of equal bodies.
	byLocation := map[location][]string{}
	for id, i := range p.Implementations {
		l := location{i.Path, i.Symbol}
		byLocation[l] = append(byLocation[l], id)
	}
	type signature struct {
		hash     string
		function bool
	}
	lost := map[signature][]string{}
	added := map[signature][]location{}
	for l, ids := range byLocation {
		if _, ok := found[l]; !ok {
			for _, id := range ids {
				i := p.Implementations[id]
				i.Missing = true
				p.Implementations[id] = i
				key := signature{i.Digest, l.symbol != ""}
				lost[key] = append(lost[key], id)
			}
		}
	}
	for l, hash := range found {
		if len(byLocation[l]) == 0 {
			key := signature{hash, l.symbol != ""}
			added[key] = append(added[key], l)
		}
	}
	for key, ls := range added {
		if ids := lost[key]; len(ids) == 1 && len(ls) == 1 {
			byLocation[ls[0]] = ids
		}
	}
	// Imported slots follow moves. Explicitly named or shared slots retain their own placement.
	bound := map[string][]string{}
	imported := map[string]string{}
	for id, n := range p.Nodes {
		if n.Imported != "" {
			imported[n.Imported] = id
		}
		if n.Implementation != "" {
			bound[n.Implementation] = append(bound[n.Implementation], id)
		}
	}
	fileNodes := map[string]string{}
	for _, symbols := range []bool{false, true} {
		for l, hash := range found {
			if (l.symbol != "") != symbols {
				continue
			}
			parent, name := directory(filepath.Dir(l.path)), filepath.Base(l.path)
			if symbols {
				name = l.symbol
				if id := fileNodes[l.path]; id != "" {
					parent = id
				}
			}
			ids := byLocation[l]
			if len(ids) == 0 {
				impl := p.discoveredID("implementation", l.path, l.symbol)
				id := p.discoveredSlot(parent, name, "declaration", impl)
				n := p.Nodes[id]
				n.Implementation = impl
				n.Imported = impl
				imported[impl] = id
				p.Nodes[id] = n
				bound[impl] = []string{id}
				ids = []string{impl}
			}
			for _, id := range ids {
				old := p.Implementations[id]
				p.Implementations[id] = Implementation{Path: l.path, Symbol: l.symbol, Digest: hash}
				// Migrate 86 slots only when there is an unambiguous original owner.
				slot := imported[id]
				if slot == "" && len(bound[id]) == 1 {
					candidate := bound[id][0]
					n := p.Nodes[candidate]
					if n.Imported == "" && (n.Name == filepath.Base(old.Path) || n.Name == old.Symbol) {
						slot = candidate
						imported[id] = slot
					}
				}
				if slot == "" {
					continue
				}
				n := p.Nodes[slot]
				n.Imported = id
				if old.Path != "" && old.Path != l.path {
					n.Name = name
					n.Parent = parent
				}
				p.Nodes[slot] = n
				if !symbols {
					fileNodes[l.path] = slot
				}
			}
		}
	}
	p.organize(scan, dirs, imported, fileNodes)
}

// A human assignment (including clearing a comment) wins over future imports.
func (p Project) describe(id, parent string, d plan.Declaration) {
	n := p.Nodes[id]
	if parent != "" {
		n.Parent = parent
	}
	n.Kind = d.Kind
	n.Signature = d.Signature
	n.Absent = false
	if n.IntentSource == "comment" || n.IntentSource == "" && n.Intent == "" && d.Doc != "" {
		n.IntentSource = "comment"
		n.Intent = ""
		if d.Doc != "" {
			n.Intent = digest([]byte(d.Doc))
			p.Intents[n.Intent] = d.Doc
		}
	}
	p.Nodes[id] = n
}

func (p Project) organize(scan *discovery, dirs, imported, fileNodes map[string]string) {
	type key struct{ parent, name string }
	groups := map[key]string{}
	reqs := map[key]string{}
	symbols := map[location]string{}
	for id, n := range p.Nodes {
		switch n.Kind {
		case "package":
			groups[key{n.Parent, n.Name}] = id
		case "requirement":
			reqs[key{n.Parent, n.Name}] = id
			n.Absent = true
			p.Nodes[id] = n
		}
	}
	for impl, id := range imported {
		i := p.Implementations[impl]
		if !i.Missing {
			symbols[location{i.Path, i.Symbol}] = id
		}
	}
	types := map[key][]string{}
	for path, file := range scan.goFiles {
		f := fileNodes[path]
		if f == "" || file.Package == "" {
			continue
		}
		k := key{dirs[filepath.Dir(path)], file.Package}
		pkg := groups[k]
		if pkg == "" {
			pkg = p.discoveredSlot(k.parent, k.name, "package", k.parent, k.name)
			groups[k] = pkg
			n := p.Nodes[pkg]
			n.Kind = "package"
			p.Nodes[pkg] = n
		}
		n := p.Nodes[f]
		n.Parent = pkg
		n.Kind = "file"
		p.Nodes[f] = n
		for symbol, d := range file.Declarations {
			id := symbols[location{path, symbol}]
			if id == "" || d.Kind == "method" {
				continue
			}
			p.describe(id, f, d)
			if d.Kind == "interface" || d.Kind == "type" {
				k := key{pkg, d.Name}
				types[k] = append(types[k], id)
			}
			for _, m := range d.Requirements {
				child := reqs[key{id, m.Name}]
				if child == "" {
					child = p.discoveredSlot(id, m.Name, "requirement", id, m.Name)
				}
				p.describe(child, id, m)
			}
		}
	}
	// A method can be defined in another file of the same package.
	for path, file := range scan.goFiles {
		f := fileNodes[path]
		if f == "" {
			continue
		}
		for symbol, d := range file.Declarations {
			id := symbols[location{path, symbol}]
			if id == "" || d.Kind != "method" {
				continue
			}
			parent := f
			if owners := types[key{p.Nodes[f].Parent, d.Receiver}]; len(owners) == 1 {
				parent = owners[0]
			}
			p.describe(id, parent, d)
		}
	}
}
