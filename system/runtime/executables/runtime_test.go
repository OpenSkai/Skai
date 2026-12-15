package executables

import (
	"context"
	"os"
	"path/filepath"
	"skyra/system/kernel/node"
	"skyra/system/kernel/run"
	"skyra/system/runtime/conversion"
	"skyra/system/runtime/reconstruction"
	"testing"
)

type reviews struct{ record conversion.Review }

func (r *reviews) Lookup(context.Context, string) (conversion.Review, conversion.Candidate, error) {
	return r.record, r.record.Inputs, nil
}

func TestWorkspace(t *testing.T) {
	dir := t.TempDir()
	root, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	store := &reviews{}
	rt := Runtime{Root: root, MaxBytes: 4096, Reviews: store}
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
	inputs := conversion.Candidate{Revision: "x", Intent: "intent", Staged: "stage", Original: node.Pin("b").Digest, Candidate: node.Pin("verified").Digest, Path: "notes/a"}
	r := &store.record
	r.Inputs = inputs
	r.Evidence = reconstruction.Evidence{Inputs: node.Digest(inputs), Suite: "suite", Compared: 5470, Total: 5470, TestsPassed: true}
	r.ApprovedDigest = r.Digest()
	exec("apply", "notes/a", "verified", false)
	r.Evidence.Varied = true
	exec("apply", "notes/a", "verified", false)
	r.ApprovedDigest = r.Digest()
	exec("apply", "notes/a", "substituted", false)
	exec("apply", "notes/a", "verified", true)
	exec("apply", "notes/a", "verified", false)
	if exec("cat", "notes/a", "", true) != "verified" {
		t.Fatal("unexpected file")
	}
}
