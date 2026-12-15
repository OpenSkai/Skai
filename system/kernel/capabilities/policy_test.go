package capabilities

import (
	"slices"
	"strings"
	"testing"

	"skyra/system/kernel/handles"
	"skyra/system/kernel/node"
)

func TestWithin(t *testing.T) {
	for _, c := range []struct {
		dir, name string
		want      bool
	}{
		{".", "a", true}, {"src", "src", true}, {"src", "src/a", true},
		{"src", "srcx", false}, {"src", "srcx/a", false}, {"src", "..", false},
		{"src", "src/../x", false}, {"src", "/src/a", false}, {"src/a", "src", false},
	} {
		if Within(c.dir, c.name) != c.want {
			t.Errorf("Within(%q, %q) != %v", c.dir, c.name, c.want)
		}
	}
}

func program(b handles.Binding, caps ...string) node.Program {
	return node.Program{Revision: "r", Root: "a", Entry: "a", Nodes: map[string]node.Node{"a": {Revision: "1", Image: "a", Directory: "src", Capabilities: caps, Bindings: []handles.Binding{b}}}, Images: map[string]node.Image{"a": node.Pin("")}, Limits: node.Limits{Processes: 1, Frames: 1, Messages: 1, Steps: 1, Bytes: 1}}
}
func authority(grants ...string) Authority {
	return Authority{Workspace: "w", Allowed: grants, Human: Approval{Workspace: "w", Grants: grants}}
}

func TestEnter(t *testing.T) {
	all := authority("read", "list", "write", "model", "studio.write")
	for _, c := range []struct {
		name string
		p    node.Program
		ok   bool
	}{
		{"directory", program(handles.Binding{FD: 3, Path: "src", Rights: []string{"read", "list"}}, "read", "list"), true},
		{"beneath", program(handles.Binding{FD: 3, Path: "src/pkg", Rights: []string{"read"}}, "read"), true},
		{"sibling prefix", program(handles.Binding{FD: 3, Path: "srcx", Rights: []string{"read"}}, "read"), false},
		{"escape", program(handles.Binding{FD: 3, Path: "src/../x", Rights: []string{"read"}}, "read"), false},
		{"open vocabulary", program(handles.Binding{FD: 3, Path: "src", Rights: []string{"studio.write"}}, "studio.write"), false},
		{"undeclared", program(handles.Binding{FD: 3, Path: "src", Rights: []string{"write"}}, "read"), false},
		{"no rights", program(handles.Binding{FD: 3, Path: "src"}, "read"), false},
		{"unapproved", program(handles.Binding{FD: 3, Path: "src", Rights: []string{"edit"}}, "edit"), false},
	} {
		if _, err := Enter(c.p, all, "a"); (err == nil) != c.ok {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	p := program(handles.Binding{FD: 3, Path: "src", Rights: []string{"write"}}, "write")
	if _, err := Enter(p, authority("read"), "a"); err == nil {
		t.Fatal("Human approval did not bound the node")
	}
	a := authority("write")
	a.Allowed = nil
	if _, err := Enter(p, a, "a"); err == nil {
		t.Fatal("workspace limit did not bound the node")
	}
}

func TestOperations(t *testing.T) {
	for name, op := range operations {
		for _, r := range op.Rights {
			if !IsRight(r) {
				t.Errorf("%s requires unknown right %s", name, r)
			}
		}
	}
	read := Operations([]string{"read"})
	if !slices.Contains(read, "cat") || slices.Contains(read, "ls") || slices.Contains(read, "write") {
		t.Fatal(read)
	}
	if op, ok := Lookup("edit"); !ok || !slices.Equal(op.Rights, []string{"edit"}) {
		t.Fatal(op)
	}
	if _, ok := Lookup("model"); ok {
		t.Fatal("model is not a descriptor operation")
	}
	if strings.Join(Rights(), " ") != "read list write edit mkdir" {
		t.Fatal(Rights())
	}
	for _, r := range Rights() {
		if Mutates(r) != (r != Read && r != List) {
			t.Fatal(r)
		}
	}
}
