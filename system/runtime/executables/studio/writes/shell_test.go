package writes_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	writes "skyra/system/runtime/executables/studio/writes"

	"skyra/system/image/studio/act"
)

func TestWorkspace(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	shell, err := writes.OpenAt(nil, act.Entry{Directory: dir, Executables: writes.Names()})
	if err != nil {
		t.Fatal(err)
	}
	defer shell.Close()
	call := func(success bool, args ...string) string {
		t.Helper()
		o := shell.Exec(act.Exec{Directory: dir, Argv: args})
		if (o.Exit == 0) != success {
			t.Fatal(args, o)
		}
		return o.Stdout
	}
	call(true, "mkdir", "a")
	call(false, "mkdir", "a")
	call(false, "mkdir", "../escape")
	call(false, "write", "a/test")
	call(true, "write", "a/test", "secret\naaa")
	call(false, "write", "a/test", "other")
	call(false, "edit", "a/test", "aa", "ambiguous")
	call(false, "edit", "a/test", "", "empty")
	call(false, "edit", "a/test", "missing", "other")
	call(false, "cat", "a/test")
	target := filepath.Join(dir, "a/test")
	link := filepath.Join(outside, "original")
	if err := os.Link(target, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Fatal(err)
	}
	call(false, "edit", "escape/original", "aaa", "fail")
	call(false, "mkdir", "escape/new")
	call(false, "write", "escape/file", "fail")
	result := shell.Exec(act.Exec{Directory: dir, Argv: []string{"edit", "test", "aaa", "bbb"}, Origins: []string{"", filepath.Join(dir, "a")}})
	if result.Exit != 0 || strings.Contains(result.Stdout, "secret") || !strings.Contains(result.Stdout, "+bbb") {
		t.Fatal(result)
	}
	for file, want := range map[string]string{link: "secret\naaa", target: "secret\nbbb"} {
		data, err := os.ReadFile(file)
		if err != nil || string(data) != want {
			t.Fatal(err, string(data))
		}
	}
}
