package guide

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	revisions "skyra/typesys-prototype/experiment/107-behavior-revisions"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestSmallContractAndOnDemandHelp(t *testing.T) {
	var e Effects
	e.Node = node.Node{Directory: t.TempDir(), Goal: "review", Executables: []string{"ls", "cat", "grep"}}
	e.Human = capabilities.All()
	e.Versioned = true
	if err := os.WriteFile(e.Node.Directory+"/demo.go", []byte("package demo\n// Count bytes.\nfunc Count(s string)int{return len(s)}"), 0600); err != nil {
		t.Fatal(err)
	}
	r, err := Boot(e.Node, e.Human)
	if err != nil {
		t.Fatal(err)
	}
	old, err := revisions.Boot(e.Node, e.Human)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.System())*3 > len(old.System()) || strings.Contains(r.System(), "next_offset") {
		t.Fatal("large contract", len(r.System()))
	}
	r.SetVersion("109")
	run := func(code string, want ...string) {
		t.Helper()
		calls := 0
		result, err := r.Run("test", images.Driver{Exec: e.Exec, Ask: func(system, delta string) (string, error) {
			calls++
			if system != r.System() || !strings.Contains(delta, "runtime.native_go=") {
				t.Fatal(delta)
			}
			if calls == 1 {
				if strings.Contains(delta, "compatibility") {
					t.Fatal("unsolicited hint", delta)
				}
				data, _ := json.Marshal(map[string]string{"program": code})
				return string(data), nil
			}
			for _, s := range want {
				if !strings.Contains(delta, s) {
					t.Fatalf("missing %s in %.1200s", s, delta)
				}
			}
			return `{"message":"done"}`, nil
		}})
		if err != nil || result.Message != "done" || calls != 2 {
			t.Fatal(err, result)
		}
	}
	run(`index=tools.help()
if runtime.native_go or runtime.remaining_calls != runtime.limits.calls-1: fail("state")
settings=runtime
create(str(settings.limits))
tools.conversion.help()
tools.capabilities.help("conversion")
tools.grep.help()
`, "Bound commands", "print() is silent", "notify_chars", "intended behavior", "tools.grep.flags.n", "runtime.native_go=false")
	r.SetNativeGo(true)
	run(`focus("sub")
if settings.focus!="sub" or not settings.native_go or settings.cwd!=received.directory.text: fail("stale state")
focus()
a=tools.project("Count")
b=tools.tree("Count")
if a.nodes[0].id.text!=b.nodes[0].id.text:fail("alias")
tools.project.help()
tools.conversion.help("compatibility")
create("same rows")`, "runtime.native_go=true", "same rows", "d.allow_change", "workspace nodes")
	run(`tools.help("context")
tools.help("planning")`, "next_offset", "common ancestor")
	run(`for i in range(runtime.limits.calls):
    tools.help("runtime")
`, "last program nearly exhausted")
	for _, topics := range []map[string]string{topics, conversionTopics} {
		for _, name := range topics {
			b, err := pages.ReadFile("help/" + name + ".md")
			if err != nil || len(b) > 4096 {
				t.Fatal(name, err, len(b))
			}
		}
	}
}

func TestHelpDoesNotGrantAccess(t *testing.T) {
	var e Effects
	e.Node = node.Node{Directory: t.TempDir(), Goal: "review", Executables: []string{"ls"}}
	e.Human = capabilities.All()
	r, err := Boot(e.Node, e.Human)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"project", "conversion", "conversion.verify"} {
		if e.Exec(node.Exec{Argv: []string{"help", name}}).Exit == 0 {
			t.Fatal(name)
		}
	}
	count := 0
	_, err = r.Run("hi", images.Driver{Exec: e.Exec, Ask: func(_, delta string) (string, error) {
		count++
		if count == 1 {
			return `{"program":"if hasattr(tools, 'project') or hasattr(tools,'conversion') or hasattr(tools,'write'): fail('unexpected grant')\ntools.help()"}`, nil
		}
		if !strings.Contains(delta, "Bound commands") || strings.Contains(delta, "tools.conversion.help()") {
			t.Fatal(delta)
		}
		return `{"message":"ok"}`, nil
	}})
	if err != nil || count != 2 {
		t.Fatal(err, count)
	}
}
