package run_test

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"skyra/system/kernel/handles"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/kernel/shell"
)

func directory(source string, rights ...string) node.Program {
	p := program(source)
	p.Nodes["a"] = node.Node{Revision: "1", Image: "a", Directory: ".", Capabilities: []string{"read", "list", "write"}, Bindings: []handles.Binding{{FD: 3, Path: "src", Rights: rights}}}
	return p
}
func drive(t *testing.T, p node.Program) (*shell.Shell, *runtime, *logbook) {
	t.Helper()
	rt, l := &runtime{}, &logbook{}
	s := &shell.Shell{Program: p, Journal: l, Runtime: rt}
	e := start(p)
	if err := s.Drive(context.Background(), &e); err != nil {
		t.Fatal(err)
	}
	if !s.State.Complete || len(s.State.Processes[1].Resources) != 0 {
		t.Fatalf("resources outlived the run: %+v", s.State)
	}
	return s, rt, l
}

func TestDirectoryDescriptors(t *testing.T) {
	for _, c := range []struct {
		name, source string
		rights       []string
		paths        []string
		denied       string
	}{
		{"file beneath", "def main(v):\n    return exec(\"read\", 3, path=\"pkg/a.go\")\n", []string{"read"}, []string{"src/pkg/a.go"}, ""},
		{"descriptor itself", "def main(v):\n    return exec(\"ls\", 3)\n", []string{"list"}, []string{"src"}, ""},
		{"open then read", "def main(v):\n    fd = open(3, \"pkg\", [\"read\"])\n    if fd != 4:\n        fail(fd)\n    return exec(\"cat\", fd, path=\"a.go\")\n", []string{"read", "write"}, []string{"src/pkg/a.go"}, ""},
		{"open attenuates", "def main(v):\n    fd = open(3, \"pkg\", [\"read\"])\n    return exec(\"write\", fd, \"x\", path=\"a.go\")\n", []string{"read", "write"}, nil, "fd 4 denies write"},
		{"open cannot widen", "def main(v):\n    return open(3, \"pkg\", [\"write\"])\n", []string{"read"}, nil, "cannot grant write"},
		{"open outside vocabulary", "def main(v):\n    return open(3, \"pkg\", [\"studio.write\"])\n", []string{"read"}, nil, "cannot grant studio.write"},
		{"parent", "def main(v):\n    return exec(\"read\", 3, path=\"..\")\n", []string{"read"}, nil, "escapes"},
		{"sibling prefix", "def main(v):\n    return exec(\"read\", 3, path=\"../srcx/a\")\n", []string{"read"}, nil, "escapes"},
		{"absolute", "def main(v):\n    return exec(\"read\", 3, path=\"/etc/passwd\")\n", []string{"read"}, nil, "escapes"},
		{"open escape", "def main(v):\n    return open(3, \"a/../../srcx\", [\"read\"])\n", []string{"read"}, nil, "escapes"},
		{"unbound number", "def main(v):\n    return exec(\"read\", 4)\n", []string{"read"}, nil, "fd 4 is not bound"},
		{"unknown operation", "def main(v):\n    return exec(\"studio.ls\", 3)\n", []string{"read"}, nil, "operation denied"},
		{"cd beneath", "def main(v):\n    cd(\"src/pkg\")\n    return \"\"\n", []string{"list"}, []string{"src/pkg"}, ""},
		{"cd sibling prefix", "def main(v):\n    cd(\"srcx\")\n    return \"\"\n", []string{"read"}, nil, "directory denied"},
		{"cd above", "def main(v):\n    cd(\"src/../..\")\n    return \"\"\n", []string{"read"}, nil, "directory denied"},
		{"cd needs read or list", "def main(v):\n    cd(\"src\")\n    return \"\"\n", []string{"write"}, nil, "directory denied"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s, rt, _ := drive(t, directory(c.source, c.rights...))
			var paths []string
			for _, x := range rt.calls {
				paths = append(paths, x.Path)
			}
			if !reflect.DeepEqual(paths, c.paths) || !strings.Contains(s.State.Result.Error, c.denied) || (c.denied == "") != (s.State.Result.Error == "") {
				t.Fatalf("%v %+v", paths, s.State.Result)
			}
		})
	}
}

// Two branches hold fd 3 on the same directory. Only one may write, and
// returning releases derived descriptors. Replay rebuilds the derived table.
func TestBranchDescriptors(t *testing.T) {
	p := directory(`def main(v):
    fd = open(3, "pkg", ["read", "write"])
    start("reader", str(fd))
    start("writer", str(fd))
    return join()
`, "read", "write")
	for id, rights := range map[string][]string{"reader": {"read"}, "writer": {"read", "write"}} {
		p.Nodes[id] = node.Node{Parent: "a", Directory: ".", Image: "b", Revision: "1", Capabilities: []string{"read", "write"}, Bindings: []handles.Binding{{FD: 3, Path: "src", Rights: rights}}}
		p.Routes = append(p.Routes, node.Invocation{From: "a", To: id, Mode: "async", Input: "4"})
	}
	p.Images["b"] = node.Pin(`def main(v):
    return exec("write", 3, "x", path="out")
`)
	s, rt, l := drive(t, p)
	if len(rt.calls) != 1 || rt.calls[0].Path != "src/out" || !strings.Contains(s.State.Frames[2].Result.Error, "fd 3 denies write") {
		t.Fatalf("%+v %+v", rt.calls, s.State.Frames[2].Result)
	}
	for _, f := range s.State.Frames {
		if f.Descriptors != nil {
			t.Fatalf("frame %d kept descriptors", f.ID)
		}
	}
	derived := false
	for i := 1; i <= len(l.records); i++ {
		r, err := run.Replay(p, l.records[:i])
		if err != nil {
			t.Fatal(err)
		}
		if f := r.Frames[1]; f != nil && !f.Finished && f.Descriptors[4].Path == "src/pkg" {
			derived = true
			if r.Processes[1].Resources["src/pkg"].References != 1 {
				t.Fatal(r.Processes[1].Resources)
			}
		}
	}
	final, err := run.Replay(p, l.records)
	if err != nil || !derived || node.Digest(final) != node.Digest(s.State) {
		t.Fatal(err, derived)
	}
}

// A descriptor number passed as data to another frame grants nothing there,
// even while the frame that opened it is live.
func TestCopiedNumber(t *testing.T) {
	p := directory(`def main(v):
    fd = open(3, "pkg", ["read"])
    return call("child", str(fd))
`, "read")
	p.Nodes["child"] = node.Node{Parent: "a", Directory: ".", Image: "b", Revision: "1"}
	p.Images["b"] = node.Pin(`def main(v):
    return exec("read", int(v))
`)
	p.Routes = []node.Invocation{{From: "a", To: "child", Input: "4", Mode: "sync"}}
	s, rt, _ := drive(t, p)
	if len(rt.calls) != 0 || !strings.Contains(s.State.Result.Error, "operation denied") && !strings.Contains(s.State.Result.Error, "fd 4 is not bound") {
		t.Fatalf("%+v %+v", rt.calls, s.State.Result)
	}
	// Even a child that holds read on its own fd 3 cannot use the parent's 4.
	n := p.Nodes["child"]
	n.Capabilities = []string{"read"}
	n.Bindings = []handles.Binding{{FD: 3, Path: "src", Rights: []string{"read"}}}
	p.Nodes["child"] = n
	s, rt, _ = drive(t, p)
	if len(rt.calls) != 0 || !strings.Contains(s.State.Result.Error, "fd 4 is not bound") {
		t.Fatalf("%+v %+v", rt.calls, s.State.Result)
	}
}
