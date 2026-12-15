package journal

import (
	"os"
	"path/filepath"
	"skyra/system/kernel/run"
	"testing"
)

func TestLockAndTail(t *testing.T) {
	name := filepath.Join(t.TempDir(), "journal")
	f, err := Open(name)
	if err != nil {
		t.Fatal(err)
	}
	if other, err := Open(name); err == nil {
		other.Close()
		t.Fatal("second writer")
	}
	if err = f.Commit(run.Record{Format: run.Format}); err != nil {
		t.Fatal(err)
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tail := range []string{`{"Format":1`, "{\"version\":110}\n"} {
		if err = os.WriteFile(name, []byte(tail), 0600); err != nil {
			t.Fatal(err)
		}
		f, err = Open(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.Records(); err == nil {
			t.Fatal("accepted incompatible tail")
		}
		f.Close()
		b, err := os.ReadFile(name)
		if err != nil || string(b) != tail {
			t.Fatal("modified rejected journal")
		}
	}
}
