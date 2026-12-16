package conversion_test

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"skyra/system/image/studio/act"
	"skyra/system/runtime/executables/studio/conversion"
	"skyra/system/runtime/project"
	reconstruction "skyra/system/runtime/reconstruction/native"
)

// The vectors are the prototype's observations (experiments 86–109 through
// the old Studio routing) on testdata/workspace. testdata/generator.go.txt
// produced them and required the consolidated service to match on every
// step before writing. Random proposal IDs, times and go test durations are
// masked; everything else, including evidence decisions, must be equal.
type step struct {
	Argv      []string `json:"argv"`
	FlagCount int      `json:"flag_count"`
	Decide    string   `json:"decide"`
	Intent    string   `json:"intent"`
}
type result struct {
	Exit   int    `json:"exit"`
	Stdout string `json:"stdout"`
	Stderr string `json:"stderr"`
	Origin string `json:"origin"`
}
type vector struct {
	Name        string   `json:"name"`
	Executables []string `json:"executables"`
	Human       []string `json:"human"`
	Native      bool     `json:"native"`
	Steps       []step   `json:"steps"`
	Results     []result `json:"results"`
}

var (
	stamp    = regexp.MustCompile(`"(accepted_at|AcceptedAt|time)":"[^"]*"`)
	duration = regexp.MustCompile(`\\t[0-9]+\.[0-9]+s`)
)

func mask(ids []string, ws string, r result) result {
	for _, p := range []*string{&r.Stdout, &r.Stderr, &r.Origin} {
		*p = strings.ReplaceAll(*p, ws, "$WS")
		if real, err := filepath.EvalSymlinks(ws); err == nil {
			*p = strings.ReplaceAll(*p, real, "$WS")
		}
	}
	r.Stdout = stamp.ReplaceAllString(r.Stdout, `"$1":"$$TIME"`)
	r.Stdout = duration.ReplaceAllString(r.Stdout, `\t$$DUR`)
	r.Stderr = duration.ReplaceAllString(r.Stderr, `\t$$DUR`)
	for i := len(ids) - 1; i >= 0; i-- {
		label := fmt.Sprintf("$P%d", i)
		r.Stdout = strings.ReplaceAll(r.Stdout, ids[i], label)
		r.Stderr = strings.ReplaceAll(r.Stderr, ids[i], label)
	}
	return r
}

func fakeAsk(system, input string) (string, error) {
	return `{"verdict":"unsure","reason":"insufficient_evidence","evidence":""}`, nil
}

func copyTree(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0700)
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0600)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func run(t *testing.T, ws string, v vector) []result {
	pending := map[string]*project.Proposal{}
	var last *project.Proposal
	var ids []string
	var out []result
	open := func() *os.Root {
		root, err := os.OpenRoot(ws)
		if err != nil {
			t.Fatal(err)
		}
		return root
	}
	for _, st := range v.Steps {
		var o act.Observation
		switch {
		case st.Intent != "":
			root := open()
			var edit project.IntentEdit
			if err := json.Unmarshal([]byte(st.Intent), &edit); err != nil {
				t.Fatal(err)
			}
			if _, err := project.ApplyIntent(root, edit); err != nil {
				o = act.Observation{Exit: 1, Stderr: err.Error()}
			}
			root.Close()
		case st.Decide != "" && last == nil:
			o = act.Observation{Exit: 1, Stderr: "no published proposal"}
		case st.Decide != "":
			root := open()
			d, err := project.DecideReviewed(root, *last, nil, st.Decide, reconstruction.ApplyBatch)
			if err != nil {
				o = act.Observation{Exit: 1, Stderr: err.Error()}
			} else {
				raw, _ := json.Marshal(d)
				o = act.Observation{Stdout: string(raw)}
			}
			root.Close()
		default:
			x := act.Exec{Directory: ws, Argv: st.Argv, FlagCount: st.FlagCount}
			// The Studio runtime refuses native operations before the
			// service when Native Go is off, as the prototype routing did.
			if len(x.Argv) > 1 && x.Argv[0] == "conversion" && !v.Native && (x.Argv[1] == "build" || x.Argv[1] == "verify" || x.Argv[1] == "draft_verify") {
				o = act.Observation{Exit: 1, Stderr: "Native Go is off"}
				break
			}
			svc := conversion.Service{Node: act.Entry{Goal: "review", Directory: ws, Executables: v.Executables}, Human: conversion.Human(v.Human), Context: context.Background(), Native: v.Native, Ask: fakeAsk, Generate: fakeAsk, GenerateInputs: fakeAsk}
			svc.Pending = func() (map[string]*project.Proposal, map[int]any, error) {
				root, err := os.OpenRoot(ws)
				if err != nil {
					return nil, nil, err
				}
				defer root.Close()
				decided, err := project.ReviewDecisions(root, pending)
				if err != nil {
					return nil, nil, err
				}
				open := map[string]*project.Proposal{}
				for id, p := range pending {
					if _, ok := decided[id]; !ok {
						open[id] = p
					}
				}
				return open, nil, nil
			}
			o = svc.Exec(x)
			if p := conversion.Published(x, o); p != nil {
				pending[p.ID] = p
				last = p
				ids = append(ids, p.ID, p.Nonce)
			}
		}
		out = append(out, mask(ids, ws, result{o.Exit, o.Stdout, o.Stderr, o.Origin}))
	}
	return out
}

func TestPrototypeVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Suites map[string][]string `json:"suites"`
		Cases  []vector            `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if got, _ := json.Marshal(conversion.Suites()); string(got) != func() string { b, _ := json.Marshal(file.Suites); return string(b) }() {
		t.Fatalf("suites %s", got)
	}
	steps := 0
	for _, v := range file.Cases {
		if v.Native && testing.Short() {
			continue
		}
		t.Run(v.Name, func(t *testing.T) {
			// A workspace outside any repository, so git sees no branch.
			ws := t.TempDir()
			copyTree(t, "testdata/workspace", ws)
			got := run(t, ws, v)
			for i := range got {
				steps++
				if got[i] != v.Results[i] {
					t.Errorf("step %d %v\nwant %+v\ngot  %+v", i, v.Steps[i].Argv, v.Results[i], got[i])
				}
			}
		})
	}
	t.Logf("%d prototype steps matched", steps)
}
