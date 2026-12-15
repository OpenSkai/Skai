package handles

import (
	"slices"
	"testing"
)

func TestOpenAttenuates(t *testing.T) {
	table := Table{}
	d, err := table.Bind([]Binding{{FD: 3, Path: "src", Rights: []string{"read", "list"}}})
	if err != nil {
		t.Fatal(err)
	}
	fd, err := table.Open(d, 3, "pkg", []string{"read"})
	if err != nil || fd != 4 || d[4].Path != "src/pkg" || !slices.Equal(d[4].Rights, []string{"read"}) {
		t.Fatal(fd, err, d)
	}
	if _, err := table.Open(d, 3, "pkg", []string{"write"}); err == nil {
		t.Fatal("open widened rights")
	}
	if _, err := table.Open(d, 4, "x", []string{"list"}); err == nil {
		t.Fatal("derived descriptor regained list")
	}
	if _, err := table.Open(d, 3, "pkg", nil); err == nil {
		t.Fatal("open without rights")
	}
	if _, err := table.Resolve(d, 4, "a.go", "list"); err == nil {
		t.Fatal("resolved a right the derived descriptor lacks")
	}
	if name, err := table.Resolve(d, 4, "a.go", "read"); err != nil || name != "src/pkg/a.go" {
		t.Fatal(name, err)
	}
	if table["src/pkg"].References != 1 || table["src"].References != 1 {
		t.Fatal(table)
	}
	table.Release(d)
	if len(table) != 0 {
		t.Fatal("release kept resources", table)
	}
	if _, err := table.Resolve(d, 3, "", "read"); err == nil {
		t.Fatal("released descriptor still resolves")
	}
}

func TestEscapes(t *testing.T) {
	table := Table{}
	d, err := table.Bind([]Binding{{FD: 3, Path: "src", Rights: []string{"read"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"..", "../srcx", "a/../../srcx", "/etc/passwd", "/", "a//b", "./a", "a/.", "a/", `..\x`[0:2]} {
		if name, err := table.Resolve(d, 3, rel, "read"); err == nil {
			t.Errorf("%q resolved to %q", rel, name)
		}
		if _, err := table.Open(d, 3, rel, []string{"read"}); err == nil {
			t.Errorf("open %q succeeded", rel)
		}
	}
	for rel, want := range map[string]string{"": "src", ".": "src", "a": "src/a", "a/b.go": "src/a/b.go", "srcx": "src/srcx"} {
		if name, err := table.Resolve(d, 3, rel, "read"); err != nil || name != want {
			t.Errorf("%q: %q %v", rel, name, err)
		}
	}
	if _, err := table.Bind([]Binding{{FD: 3, Path: "../x", Rights: []string{"read"}}}); err == nil {
		t.Fatal("bound an escaping path")
	}
	if _, err := table.Bind([]Binding{{FD: 2, Path: "x", Rights: []string{"read"}}}); err == nil {
		t.Fatal("bound a reserved fd")
	}
}

func TestOtherFrameNumbers(t *testing.T) {
	table := Table{}
	a, _ := table.Bind([]Binding{{FD: 3, Path: ".", Rights: []string{"read", "write"}}})
	b, _ := table.Bind([]Binding{{FD: 3, Path: ".", Rights: []string{"read"}}})
	fd, err := table.Open(a, 3, "out", []string{"write"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := table.Resolve(b, fd, "", "write"); err == nil {
		t.Fatal("a number from another frame granted write")
	}
	if _, err := table.Resolve(b, 3, "out", "write"); err == nil {
		t.Fatal("read-only frame wrote through its own fd 3")
	}
	if _, err := table.Resolve(a, 3, "out", "write"); err != nil {
		t.Fatal(err)
	}
}
