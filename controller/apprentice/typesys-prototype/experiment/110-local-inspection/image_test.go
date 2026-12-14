package observation

import (
	"encoding/json"
	"strings"
	"testing"

	guide "skyra/typesys-prototype/experiment/109-on-demand-help"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestThinkInspection(t *testing.T) {
	var e guide.Effects
	e.Node = node.Node{Directory: t.TempDir(), Goal: "review", Executables: []string{"ls", "cat"}}
	e.Human = capabilities.All()
	e.Versioned = true
	r, err := Boot(e.Node, e.Human)
	if err != nil {
		t.Fatal(err)
	}
	old, err := guide.Boot(e.Node, e.Human)
	if err != nil || old.ImageSHA256() == r.ImageSHA256() || old.System() != r.System() {
		t.Fatal("image or prompt changed unexpectedly", err)
	}
	calls := 0
	result, err := r.Run("test", images.Driver{Exec: e.Exec, Ask: func(system, delta string) (string, error) {
		calls++
		if calls == 1 {
			raw, _ := json.Marshal(map[string]string{"program": `
inspect(runtime.limits)
st=tools.conversion.status()
inspect(dir(st))
inspect(st,max_chars=12)
inspect(tools.conversion.status.help().stdout)
`})
			return string(raw), nil
		}
		for _, s := range []string{"notify_chars", "json_text", "next_offset", "no .stdout", "summary", "blockers", "local"} {
			if !strings.Contains(delta, s) {
				t.Fatalf("missing %q in %.1800s", s, delta)
			}
		}
		return `{"message":"ok"}`, nil
	}})
	if err != nil || result.Message != "ok" || calls != 2 {
		t.Fatal(result, err)
	}
}
