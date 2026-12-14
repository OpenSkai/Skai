// Package readonly supplies a small read-only command dialect to the experiments.
// File operands are opened by the driver. No model-supplied path reaches a subprocess.
package readonly

import (
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"skyra/typesys-prototype/act"
	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly/spec"
)

var Names = strings.Join(spec.Names(), " ")

const Usage = "Use relative paths. ls, du take an optional path. pwd takes none. grep takes a pattern and one file. Others take one path. Use plain ls for reusable filenames, ls.flags.a for hidden entries. file reads stdin, stat reports mode, bytes and modification time, du reports logical bytes."

type Shell struct {
	root      *os.Root
	directory string
	grants    []string
}

func Allowed(name string) bool { _, ok := spec.Lookup(name); return ok }
func Open(n node.Node) (*Shell, error) {
	return OpenAt(nil, n.Directory, n)
}

// OpenAt keeps directory resolution anchored to the parent grant.
func OpenAt(parent *os.Root, path string, n node.Node) (*Shell, error) {
	for _, name := range n.Executables {
		if !Allowed(name) {
			return nil, fmt.Errorf("unknown read-only executable %q", name)
		}
	}
	var root *os.Root
	var err error
	if parent == nil {
		root, err = os.OpenRoot(path)
	} else {
		root, err = parent.OpenRoot(path)
	}
	if err != nil {
		return nil, err
	}
	return &Shell{root, n.Directory, slices.Clone(n.Executables)}, nil
}
func (s *Shell) Close() error { return s.root.Close() }

const maxOutput = 32 << 10

type output struct {
	buf      bytes.Buffer
	overflow bool
	limit    int
}

func (o *output) Write(p []byte) (int, error) {
	if len(p) > o.limit-o.buf.Len() {
		o.overflow = true
		return 0, fmt.Errorf("output exceeds %d bytes", o.limit)
	}
	return o.buf.Write(p)
}

// A dash-prefixed path is still a path. Suggest switches only after lookup fails.
func statFailure(name, path string, flags map[string]string, err error) node.Observation {
	if os.IsNotExist(err) {
		msg := fmt.Sprintf("%s: path %q does not exist", name, path)
		if strings.HasPrefix(path, "-") && len(path) > 1 {
			var hints []string
			for _, ch := range path[1:] {
				if flags[string(ch)] == "" {
					return failure(fmt.Errorf("%s", msg))
				}
				hints = append(hints, "tools."+name+".flags."+string(ch))
			}
			msg += ". For flags use " + strings.Join(hints, ", ") + " before operands"
		}
		return failure(fmt.Errorf("%s", msg))
	}
	if pe, ok := err.(*os.PathError); ok {
		err = pe.Err
	}
	return failure(fmt.Errorf("%s: path %q: %w", name, path, err))
}

func failure(err error) node.Observation           { return node.Observation{Exit: 1, Stderr: err.Error()} }
func (s *Shell) Exec(e node.Exec) node.Observation { return s.exec(e, maxOutput) }

// ExecHeld is for Think's selective context image. Its projection bounds what
// enters a prompt independently of the amount retained by the driver.
func (s *Shell) ExecHeld(e node.Exec) node.Observation { return s.exec(e, act.MaxHeldBytes) }

func (s *Shell) exec(e node.Exec, limit int) node.Observation {
	cwd, err := filepath.Rel(s.directory, e.Directory)
	if err != nil || !filepath.IsLocal(cwd) || len(e.Argv) == 0 {
		return failure(fmt.Errorf("exec outside node grant"))
	}
	name, args := e.Argv[0], e.Argv[1:]
	if name == "cd" {
		if e.FlagCount != 0 {
			return failure(fmt.Errorf("cd does not accept flags"))
		}
		if len(args) > 1 {
			return failure(fmt.Errorf("cd expects at most one path"))
		}
		target := "."
		if len(args) == 1 {
			target, err = s.path(e, cwd, 1)
			if err != nil {
				return failure(err)
			}
		}
		info, err := s.root.Stat(target)
		if err != nil {
			return statFailure(name, target, nil, err)
		}
		if !info.IsDir() {
			return failure(fmt.Errorf("not a directory"))
		}
		return node.Observation{Stdout: filepath.Join(s.directory, target)}
	}
	if !slices.Contains(s.grants, name) {
		return failure(fmt.Errorf("exec outside node grant"))
	}
	// Interpret only explicitly tagged leading handles as switches. A filename
	// or search pattern that happens to start with "-" stays an operand.
	if e.FlagCount < 0 || e.FlagCount > len(args) {
		return failure(fmt.Errorf("invalid flag count"))
	}
	flags := args[:e.FlagCount]
	args = args[e.FlagCount:]
	cmdSpec, _ := spec.Lookup(name)
	for _, flag := range flags {
		if len(flag) != 2 || flag[0] != '-' || cmdSpec.Flags[flag[1:]] == "" {
			return failure(fmt.Errorf("%s: unsupported flag %q", name, flag))
		}
	}
	if name == "pwd" && len(args) == 0 {
		return node.Observation{Stdout: e.Directory + "\n"}
	}
	path := cwd
	// ls and du with no operand use the current directory. For grep only
	// the last argument is a path, even if the pattern came from a tool.
	switch {
	case (name == "ls" || name == "du") && len(args) == 0:
	case name == "grep" && len(args) == 2:
		path, err = s.path(e, cwd, e.FlagCount+2)
	case name != "pwd" && name != "grep" && len(args) == 1:
		path, err = s.path(e, cwd, e.FlagCount+1)
	default:
		return failure(fmt.Errorf("wrong arguments for %s", name))
	}
	if err != nil {
		return failure(err)
	}
	info, err := s.root.Stat(path)
	if err != nil {
		operand := path
		if len(args) > 0 {
			operand = args[len(args)-1]
		}
		return statFailure(name, operand, cmdSpec.Flags, err)
	}
	switch name {
	case "stat":
		return node.Observation{Stdout: fmt.Sprintf("%s %d %s\n", info.Mode(), info.Size(), info.ModTime().UTC())}
	case "ls":
		entries, err := fs.ReadDir(s.root.FS(), filepath.Clean(path))
		if err != nil {
			return failure(err)
		}
		var b strings.Builder
		for _, entry := range entries {
			if !slices.Contains(flags, "-a") && strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			if slices.Contains(flags, "-l") {
				meta, err := s.root.Lstat(filepath.Join(path, entry.Name()))
				if err != nil {
					return failure(err)
				}
				fmt.Fprintf(&b, "%s %s %s ", meta.Mode(), sizeText(meta.Size(), flags), meta.ModTime().UTC().Format("2006-01-02 15:04"))
			}
			if b.Len()+len(entry.Name())+1 > limit {
				return failure(fmt.Errorf("listing too large"))
			}
			b.WriteString(entry.Name())
			b.WriteByte('\n')
		}
		return node.Observation{Stdout: b.String(), Origin: filepath.Join(s.directory, path)}
	case "du":
		var size int64
		err := fs.WalkDir(s.root.FS(), filepath.Clean(path), func(entryPath string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.Type().IsRegular() {
				i, err := s.root.Lstat(entryPath)
				if err != nil {
					return err
				}
				size += i.Size()
			}
			return nil
		})
		if err != nil {
			return failure(err)
		}
		return node.Observation{Stdout: sizeText(size, flags) + "\n"}
	}
	if !info.Mode().IsRegular() {
		return failure(fmt.Errorf("expected regular file"))
	}
	f, err := s.root.Open(path)
	if err != nil {
		return failure(err)
	}
	defer f.Close()
	argv := slices.Clone(flags)
	switch name {
	case "grep":
		argv = append(argv, "-e", args[0])
	case "file":
		argv = append(argv, "-")
	case "cat", "head", "tail", "wc":
	default:
		return failure(fmt.Errorf("unsupported reader"))
	}
	binary := "/usr/bin/" + name
	if name == "cat" {
		binary = "/bin/cat"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, argv...)
	stdout, stderr := output{limit: limit}, output{limit: maxOutput}
	cmd.Env = []string{"LC_ALL=C"}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = f, &stdout, &stderr
	err = cmd.Run()
	if stdout.overflow {
		return failure(fmt.Errorf("output exceeds %d bytes", limit))
	}
	if stderr.overflow {
		return failure(fmt.Errorf("output exceeds %d bytes", maxOutput))
	}
	if ctx.Err() != nil {
		return failure(ctx.Err())
	}
	if err != nil && (cmd.ProcessState == nil || cmd.ProcessState.ExitCode() <= 0) {
		return failure(err)
	}
	return node.Observation{Exit: cmd.ProcessState.ExitCode(), Stdout: stdout.buf.String(), Stderr: stderr.buf.String()}
}

// Resolve logical paths relative to the node, never the host process.
// os.Root checks symlinks when the resulting path is used.
func (s *Shell) path(e node.Exec, cwd string, index int) (string, error) {
	path := e.Argv[index]
	if path == "" {
		return "", fmt.Errorf("empty path")
	}
	var err error
	if filepath.IsAbs(path) {
		path, err = filepath.Rel(s.directory, path)
	} else {
		if index < len(e.Origins) && e.Origins[index] != "" {
			cwd, err = filepath.Rel(s.directory, e.Origins[index])
			if err != nil || !filepath.IsLocal(cwd) {
				return "", fmt.Errorf("origin outside node")
			}
		}
		path = filepath.Join(cwd, path)
	}
	if err != nil || !filepath.IsLocal(path) {
		return "", fmt.Errorf("path outside node")
	}
	return path, nil
}

func sizeText(size int64, flags []string) string {
	if !slices.Contains(flags, "-h") {
		return fmt.Sprint(size)
	}
	value := float64(size)
	for _, unit := range []string{"B", "KiB", "MiB", "GiB", "TiB", "PiB", "EiB"} {
		if value < 1024 {
			return fmt.Sprintf("%.3g%s", value, unit)
		}
		value /= 1024
	}
	return fmt.Sprint(size)
}

// ResolvePath applies the same cwd and handle origin rules to external drivers.
func (s *Shell) ResolvePath(e node.Exec, index int) (string, error) {
	cwd, err := filepath.Rel(s.directory, e.Directory)
	if err != nil || !filepath.IsLocal(cwd) || index < 1 || index >= len(e.Argv) {
		return "", fmt.Errorf("exec outside node grant")
	}
	return s.path(e, cwd, index)
}
