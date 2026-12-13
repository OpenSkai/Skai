package conversion

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"skyra/typesys-prototype/act"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	selective "skyra/typesys-prototype/experiment/88-selective-context"
	reconstruction "skyra/typesys-prototype/experiment/92-reconstruction"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/manual"
	"skyra/typesys-prototype/experiment/node"
)

func TestDiscovery(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	for path, data := range map[string]string{"go.mod": "module demo\n\ngo 1.25\n", "sub/demo.go": "package demo\n// Count returns the byte length.\nfunc Count(s string) int {return len(s)}\nfunc Missing(){}", "away.go": "package away\nfunc Other(){}"} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	s, err := project.Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(root, s)
	if err != nil {
		t.Fatal(err)
	}
	n := node.Node{Goal: "review", Directory: dir, Executables: []string{"ls", "cat", "grep"}}
	human := capabilities.All()
	r, err := Boot(n, human)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(r.System(), "conversion") || strings.Contains(r.System(), "Converting a repository") {
		t.Fatal("domain instructions in prefix")
	}
	trace := r.NewTrace()
	record := func(program string) {
		t.Helper()
		e := Effects{Human: human, Effects: selective.Effects{Node: n, Versioned: true}}
		asks := 0
		_, err := trace.Record(r, "test", images.Driver{Notify: func(act.Status) {}, Exec: e.Exec, Ask: func(system, delta string) (string, error) {
			asks++
			if asks == 1 {
				raw, _ := json.Marshal(map[string]string{"program": program + "\nnotify(\"note\",\"checked\")"})
				return string(raw), nil
			}
			if strings.Contains(delta, "refused") {
				t.Fatal(delta)
			}
			return `{"message":"done"}`, nil
		}})
		if err != nil || len(trace.Turns[len(trace.Turns)-1].Status) != 1 {
			t.Fatal("no successful probe", err)
		}
	}
	record(`caps=tools.capabilities()
if "conversion" not in caps.stdout.text or "scope" not in caps.stdout.text: fail("catalog")
if "matching lines" not in tools.grep.help().stdout.text: fail("help")
if "new file" not in tools.capabilities.help("write").stdout.text or hasattr(tools,"write"): fail("attenuation")
if "Skyra program" not in tools.conversion.help().stdout.text: fail("suite")
focus("sub")
status=tools.conversion.status()
if status.summary.responsibilities.text!="2" or status.summary.candidates.text!="1": fail("counts")
m=tools.conversion.missing_intents()
if len(m.nodes)!=1 or m.nodes[0].name.text!="Missing": fail("scope")
proposal=propose_intent(m.nodes[0],"Describe the work.")
c=tools.conversion.candidates()
leaf=c.nodes[0]
if tools.conversion.inspect(leaf.id).nodes[0].name.text!="Count":fail("inspect")
if len(tools.conversion.verifications(leaf).records)!=0:fail("empty")`)
	if _, err := root.Stat(".skyra/conversion"); !os.IsNotExist(err) {
		t.Fatal("query wrote to workspace")
	}
	var q reconstruction.Request
	for id, n := range s.Project.Nodes {
		if n.Name == "Count" {
			q = reconstruction.Request{TreeID: s.Project.ID, Branch: s.Branch, Head: s.Head, Node: id, Revision: n.Revision}
		}
	}
	draft, err := reconstruction.Run(context.Background(), root, "reconstruct", q, func(string, string) (string, error) { return "func Count(s string) int {return len([]byte(s))}", nil })
	if err != nil {
		t.Fatal(err)
	}
	q.Candidate = draft.Candidate
	v, err := reconstruction.Run(context.Background(), root, "verify", q, nil)
	if err != nil || v.Verified == "" {
		t.Fatal(err, v)
	}
	record(`summary=tools.conversion.status().summary
if summary.reconstructed.text!="1" or summary.matched.text!="1":fail("persistence")
history=tools.conversion.verifications(leaf)
if len(history.records)!=2 or history.records[0].outcome.text!="matched":fail("history")`)
	// A build tag can exclude the file without changing the declaration revision.
	path := filepath.Join(dir, "sub/demo.go")
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, append([]byte("//go:build frozen\n\n"), original...), 0600); err != nil {
		t.Fatal(err)
	}
	record(`summary=tools.conversion.status().summary
if summary.reconstructed.text!="0" or summary.matched.text!="0" or summary.historical_only.text!="1":fail("excluded evidence")
history=tools.conversion.verifications(leaf)
if len(history.records)!=2:fail("lost history")
for entry in history.records:
    if entry.current.text!="false" or entry.candidate_reusable.text!="false" or "build constraints" not in entry.inactive_reason.text:fail("excluded record")`)
	if err = os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	record(`summary=tools.conversion.status().summary
if summary.matched.text!="1" or summary.historical_only.text!="0":fail("eligibility restored")`)
	if err := s.Project.SetIntent(q.Node, "A revised goal."); err != nil {
		t.Fatal(err)
	}
	if _, err = project.Save(root, s); err != nil {
		t.Fatal(err)
	}
	record(`summary=tools.conversion.status().summary
if summary.matched.text!="0" or summary.historical_only.text!="1": fail("stale")
if tools.conversion.verifications(leaf).records[0].current.text!="false":fail("obsolete")`)
	if err := os.RemoveAll(filepath.Join(dir, ".skyra")); err != nil {
		t.Fatal(err)
	}
	if _, err = trace.Replay(Image(human), capabilities.Command); err != nil {
		t.Fatal(err)
	}
}

func TestGrants(t *testing.T) {
	h := capabilities.All()
	for _, name := range h.Names() {
		d, ok := manual.Lookup(name)
		if !ok || d.Description == "" || d.Inputs == "" || d.Output == "" || d.Example == "" {
			t.Fatal(name)
		}
	}
	n := node.Node{Goal: "check", Directory: t.TempDir(), Executables: []string{"ls"}}
	e := Effects{Human: h, Effects: selective.Effects{Node: n}}
	if strings.Contains(e.Exec(node.Exec{Argv: []string{"capabilities"}}).Stdout, "conversion") {
		t.Fatal("ungranted discovery")
	}
	for _, a := range [][]string{{"conversion", "status", "."}, {"help", "conversion"}, {"conversion", "accept", "."}} {
		if e.Exec(node.Exec{Argv: a}).Exit == 0 {
			t.Fatal(a)
		}
	}
	r, err := Boot(n, h)
	if err != nil {
		t.Fatal(err)
	}
	_, err = r.Run("test", images.Driver{Exec: e.Exec, Ask: func(_, d string) (string, error) {
		if strings.Contains(d, "program_end") {
			if !strings.Contains(d, "refused") {
				t.Fatal(d)
			}
			return `{"message":"done"}`, nil
		}
		return `{"program":"tools.conversion.status()"}`, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
}
