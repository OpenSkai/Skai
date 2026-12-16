package executables

import (
	"context"
	"os"
	"path/filepath"
	"skyra/system/kernel/run"
	"testing"
)

func TestWorkspace(t *testing.T) {
	dir := t.TempDir()
	root, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	rt := Runtime{Root: root, MaxBytes: 4096}
	exec := func(op, path, value string, want bool) string {
		t.Helper()
		o, e := rt.Exec(context.Background(), run.Execute{Operation: op, Path: path, Value: value})
		if (e == nil) != want {
			t.Fatalf("%s %s: %v", op, path, e)
		}
		return o.Outcome.Value
	}
	exec("mkdir", "notes", "", true)
	exec("write", "notes/a", "aaa", true)
	exec("write", "notes/a", "oops", false)
	exec("edit", "notes/a", `{"Old":"aa","New":"b"}`, false)
	exec("edit", "notes/a", `{"Old":"aaa","New":"b"}`, true)
	if err = os.Symlink("notes", filepath.Join(dir, "alias")); err != nil {
		t.Fatal(err)
	}
	exec("write", "alias/b", "x", false)
	exec("read", "alias/a", "", false)
	exec("read", "../a", "", false)
	if exec("cat", "notes/a", "", true) != "b" {
		t.Fatal("unexpected file")
	}
}
