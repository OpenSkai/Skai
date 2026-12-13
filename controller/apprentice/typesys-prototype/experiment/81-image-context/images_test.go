package contextimages

import (
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	"skyra/typesys-prototype/experiment/node"
	"strings"
	"testing"
)

func machine(t *testing.T, i images.Image) *images.Runtime {
	t.Helper()
	r, err := images.Boot(node.Node{Goal: "read", Directory: ".", Executables: []string{"cat", "ls"}}, i)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestImagePolicy(t *testing.T) {
	calls := 0
	driver := images.Driver{Exec: func(e node.Exec) node.Observation {
		calls++
		if e.Argv[1] != "spec.md" || e.FlagCount != 0 {
			t.Fatal(e)
		}
		return node.Observation{Stdout: "answer"}
	}}
	program := `filename="spec"+".md"
r=tools.cat(filename)
done(r.stdout,received.goal,r.stdout)`
	r := machine(t, Human())
	trace := r.NewTrace()
	result, err := trace.Record(r, program, driver)
	if err != nil || result.End.Kind != "done" || r.Snapshot().Authored[2] != "human" || r.Snapshot().Held[2] != "spec.md" {
		t.Fatal(err, result.End)
	}
	if _, err := trace.Replay(Human()); err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{program, `context="create"
tools.cat("spec.md")`, `done("fiction")`, `create("spec.md")`} {
		res, err := machine(t, Act()).Run(src, driver)
		if err != nil || res.End.Kind != "refused" {
			t.Fatal(src, err, res.End)
		}
	}
	if calls != 1 {
		t.Fatal(calls)
	}
}

func TestThink(t *testing.T) {
	r := machine(t, Think())
	trace := r.NewTrace()
	asks := 0
	d := images.Driver{Exec: func(e node.Exec) node.Observation {
		if e.Argv[0] == "ls" {
			return node.Observation{Origin: "archive", Stdout: "note.md\n"}
		}
		if e.Argv[1] != "note.md" || e.Origins[1] != "archive" {
			t.Fatal(e)
		}
		return node.Observation{}
	}, Ask: func(system, delta string) (string, error) {
		asks++
		switch asks {
		case 1:
			return `{"program":"p=create(\"archive\")\nlisting=tools.ls(p)"}`, nil
		case 2:
			if !strings.Contains(delta, `"authored":{"3":"think"}`) {
				t.Fatal(delta)
			}
		case 3:
			return `{"program":"tools.cat(listing.stdout.lines()[0])\ntools.ls(p)"}`, nil
		}
		return `{"message":"ok"}`, nil
	}}
	for _, msg := range []string{"read", "again"} {
		if _, err := trace.Record(r, msg, d); err != nil {
			t.Fatal(err)
		}
	}
	if len(r.Snapshot().Authored) != 1 || asks != 4 {
		t.Fatal(r.Snapshot(), asks)
	}
	if _, err := trace.Replay(Think()); err != nil {
		t.Fatal(err)
	}
}

func TestMissingReferenceAndPolicy(t *testing.T) {
	r := machine(t, Human())
	res, err := r.Run("held(900)", images.Driver{Exec: func(node.Exec) node.Observation { t.Fatal("unexpected call"); return node.Observation{} }})
	if err != nil || res.End.Kind != "refused" || len(r.Snapshot().Authored) != 0 {
		t.Fatal(err, res.End)
	}
	if _, err := images.Boot(node.Node{}, images.Image{Name: "bad", Source: "context = 1\n" + Human().Source[strings.Index(Human().Source, "system = "):]}); err == nil {
		t.Fatal("accepted unknown policy")
	}
}
