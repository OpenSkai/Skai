package selective

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly"
)

func TestSmallPeeks(t *testing.T) {
	r, err := Boot(node.Node{Directory: "."}, capabilities.Readers())
	if err != nil {
		t.Fatal(err)
	}
	asks := 0
	_, err = r.Run("probe", images.Driver{Exec: func(node.Exec) node.Observation { t.Fatal("unexpected tool"); return node.Observation{} }, Ask: func(_, delta string) (string, error) {
		asks++
		switch asks {
		case 1:
			return program(`u = create("═"*10+"END")
inspect(u,metadata_only=True)
inspect(u,offset=1,max_chars=3)
s = hold(create("a && b < c > d"))
inspect(s)`), nil
		case 2:
			for _, want := range []string{`"bytes":33`, `"json_bytes":35`, `"line_chars":13`, `"page_bytes":35`, `"items":["═══"]`, `"next_offset":4`, "a && b < c > d"} {
				if !strings.Contains(delta, want) {
					t.Fatal(want, delta)
				}
			}
			if strings.Contains(delta, "END") || strings.Contains(delta, `\u003e`) {
				t.Fatal(delta)
			}
			return program(`b=hold(create("a"*20000))
inspect(b,offset=15000,metadata_only=True)
inspect(b,offset=15000)
inspect(b,offset=15000)`), nil
		case 3:
			if strings.Count(delta, "a") < 8188 || !strings.Contains(delta, `"next_offset":18188`) {
				t.Fatal("shared budget", len(delta))
			}
			return program(`z=hold(create("═"*20000))
inspect(z,metadata_only=True)`), nil
		case 4:
			if strings.Contains(delta, "═") || !strings.Contains(delta, `"next_offset":2730`) || !strings.Contains(delta, `"page_bytes":8192`) {
				t.Fatal(delta)
			}
		}
		return `{"message":"ok"}`, nil
	}})
	if err != nil || asks != 4 {
		t.Fatal(err, asks)
	}
}

func TestReadLargeSingleLine(t *testing.T) {
	dir := t.TempDir()
	n := node.Node{Directory: dir, Executables: []string{"cat", "head"}}
	shell, err := readonly.Open(n)
	if err != nil {
		t.Fatal(err)
	}
	defer shell.Close()
	const size = 126407
	line := strings.Repeat("x", size-3) + "END"
	if err := os.WriteFile(filepath.Join(dir, "long"), []byte(line), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := Boot(n, capabilities.Readers())
	if err != nil {
		t.Fatal(err)
	}
	asks := 0
	_, err = r.Run("probe", images.Driver{Exec: shell.ExecHeld, Ask: func(_, delta string) (string, error) {
		asks++
		if asks == 1 {
			return program(`h=tools.head("long")
v=hold(tools.cat("long"))
inspect(v.stdout,metadata_only=True)
inspect(v.stdout,offset=126404,max_chars=3)`), nil
		}
		if len(delta) > 1400 || strings.Count(delta, fmt.Sprintf(`"bytes":%d`, size)) != 2 || !strings.Contains(delta, `"next_offset":8190`) || !strings.Contains(delta, `"items":["END"]`) {
			t.Fatal("bad projection", len(delta))
		}
		return `{"message":"ok"}`, nil
	}})
	if err != nil || asks != 2 {
		t.Fatal(err, asks)
	}
	for _, b := range r.Bindings() {
		if b.Name == "v" || b.Name == "h" {
			if b.Value.(map[string]any)["stdout"] != line {
				t.Fatal("incomplete result")
			}
		}
	}
}

func TestOriginalProjectionReplay(t *testing.T) {
	n := node.Node{Directory: "."}
	old, err := Original(n, capabilities.Readers())
	if err != nil {
		t.Fatal(err)
	}
	cur, err := Boot(n, capabilities.Readers())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []*images.Runtime{old, cur} {
		asks := 0
		run := r.Run
		if r == cur {
			run = func(s string, d images.Driver) (images.Result, error) { return cur.ReplayWith(old, s, d) }
		}
		_, err := run("original", images.Driver{Exec: func(node.Exec) node.Observation { return node.Observation{} }, Ask: func(_, delta string) (string, error) {
			asks++
			if asks == 1 {
				return program(`focus("docs")
u=create(">"+"a"*20000)
inspect(u)`), nil
			}
			if !strings.Contains(delta, `\u003e`) || !strings.Contains(delta, `"next_offset":4096`) {
				t.Fatal("legacy page changed")
			}
			return `{"message":"ok"}`, nil
		}})
		if err != nil || asks != 2 || r.Snapshot().Selection.Focus != "docs" {
			t.Fatal(err, asks)
		}
	}
}
