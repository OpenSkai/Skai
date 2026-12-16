package reconstruction

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStudioStaging(t *testing.T) {
	root := t.TempDir()
	put := func(path, data string) {
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("system/go.mod", "module skyra/system\n\ngo 1.25.0\nrequire skyra/typesys-prototype v0.0.0\n"+studioReplace+"\n")
	put("system/cmd/studio/main.go", "package main\nimport lib \"skyra/typesys-prototype\"\nfunc main(){lib.Call()}")
	put(prototypePath+"/go.mod", "module skyra/typesys-prototype\n\ngo 1.25.0\n")
	put(prototypePath+"/lib.go", "package lib\nfunc Call(){}")
	r, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	stage := func(base string) string {
		dir := t.TempDir()
		if err := os.CopyFS(dir, os.DirFS(filepath.Join(root, base))); err != nil {
			t.Fatal(err)
		}
		var inputs bytes.Buffer
		if err := stageCompanion(r, base, dir, json.NewEncoder(&inputs)); err != nil {
			t.Fatal(err)
		}
		work, target, prefix := studioBuildTarget(dir)
		if target != "./cmd/studio" || prefix != "system-" {
			t.Fatal(target, prefix)
		}
		list, err := runGo(context.Background(), work, "list", "-deps", target)
		if err != nil || !strings.Contains(list, "skyra/typesys-prototype") {
			t.Fatal(list, err)
		}
		return inputs.String()
	}
	stage(prototypePath)
	first := stage("system")
	put(prototypePath+"/lib.go", "package lib\nfunc Call(){println(1)}")
	if first == stage("system") {
		t.Fatal("stale evidence")
	}
}

func TestIndependentSystemFingerprint(t *testing.T) {
	dir := t.TempDir()
	for _, sub := range []string{"system", prototypePath} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0700); err != nil {
			t.Fatal(err)
		}
	}
	put := func(p, data string) {
		if err := os.WriteFile(filepath.Join(dir, p), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	put("system/go.mod", "module skyra/system\n\ngo 1.25.0\n")
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	for _, v := range []string{"one", "two"} {
		put(prototypePath+"/lib.go", v)
		var b bytes.Buffer
		if err := stageCompanion(root, "system", t.TempDir(), json.NewEncoder(&b)); err != nil || b.Len() != 0 {
			t.Fatal(b.String(), err)
		}
	}
}
