package main

import (
	"os"
	"path/filepath"
	"testing"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
)

func TestSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "trace.json")
	trace := images.Trace{Turns: []images.Turn{{User: "first"}}}
	if err := save(path, &trace); err != nil {
		t.Fatal(err)
	}
	if err := save(path, &trace); !os.IsExist(err) {
		t.Fatalf("first write replaced a trace: %v", err)
	}
	trace.Turns = append(trace.Turns, images.Turn{User: "second"})
	if err := save(path, &trace); err != nil {
		t.Fatal(err)
	}
	var restored images.Trace
	if err := load(path, &restored); err != nil || len(restored.Turns) != 2 {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm()&0077 != 0 {
		t.Fatal("trace permissions", err)
	}
}
