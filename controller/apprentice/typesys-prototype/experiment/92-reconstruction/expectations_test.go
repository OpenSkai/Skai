package reconstruction

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	project "skyra/typesys-prototype/experiment/86-living-tree"
)

func TestChallengeTypes(t *testing.T) {
	for _, tc := range []struct{ kind, value string }{
		{"int", "0"}, {"int", "-5"}, {"bool", "false"}, {"string", `""`}, {"string", `"unsure"`},
	} {
		c, err := parseCases([]byte(`[{"input":"","expected":`+tc.value+`}]`), "func f(s string) "+tc.kind)
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(c.Cases)
		if !strings.Contains(string(raw), `"expected":`+tc.value) {
			t.Fatal(string(raw))
		}
	}
	for _, raw := range []string{
		`[{"input":"s","expected":null}]`, `[{"input":"s","expected":"3"}]`, `[{"input":"s","expected":true}]`,
		`[{"input":"s","expected":1.5}]`, `[{"input":"s","expected":3,"unsure":true}]`,
		`[{"input":"s"}]`, `[{"input":"s","expected":1},{"input":"s","expected":2}]`,
	} {
		if _, err := parseCases([]byte(raw), "func f(s string) int"); err == nil {
			t.Fatal("accepted", raw)
		}
	}
}

func TestThreeWayAndLegacyUpgrade(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	for path, data := range map[string]string{
		"go.mod":  "module demo\ngo 1.25\n",
		"demo.go": "package demo\n// Size computes a result.\nfunc Size(s string) int {return len(s)}\n",
	} {
		if err = r.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := project.Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(r, s)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for k, n := range s.Project.Nodes {
		if n.Name == "Size" {
			id = k
		}
	}
	path := challengePath(&s, id)
	if err := r.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := r.WriteFile(path, []byte(`["ok","one","two","six","seven","maybe"]`), 0600); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	q := Request{TreeID: s.Project.ID, Node: id, Revision: s.Project.Nodes[id].Revision, Candidate: "func Size(s string) int {return len(s)}"}
	legacy, err := Run(ctx, r, "verify", q, nil)
	if err != nil || legacy.Verified == "" || len(legacy.Samples.ChallengeResults) != 0 {
		t.Fatal(err, legacy)
	}
	if _, err = GenerateChallenge(ctx, r, &s, id, func(_, input string) (string, error) {
		return `[{"input":"wrong","expected":0}]`, nil
	}); err == nil {
		t.Fatal("lost previous inputs")
	}
	suite, err := GenerateChallenge(ctx, r, &s, id, func(_, input string) (string, error) {
		var fields map[string]json.RawMessage
		if json.Unmarshal([]byte(input), &fields) != nil || len(fields) != 3 || fields["Signature"] == nil || fields["Intent"] == nil || fields["Inputs"] == nil {
			t.Fatal(input)
		}
		return `[{"input":"ok","expected":2},{"input":"one","expected":3},{"input":"two","expected":4},{"input":"six","expected":9},{"input":"seven","expected":8},{"input":"maybe","unsure":true}]`, nil
	})
	if err != nil || len(suite.Cases) != 6 {
		t.Fatal(err, suite)
	}
	matched, err := Run(ctx, r, "verify", q, nil)
	if err != nil || matched.Verified == "" || matched.Verified == legacy.Verified || matched.Samples.Mismatches != 0 || matched.Samples.AgreementCounts["original_candidate"] != 3 || !strings.Contains(matched.Warning, "challenger") {
		t.Fatal(err, matched)
	}
	q.Candidate = `func Size(s string) int {if len(s)==3{return 4};return len(s)}`
	result, err := Run(ctx, r, "verify", q, nil)
	if err != nil || result.Verified != "" || result.Counterexample.Source != "base" {
		t.Fatal(err, result)
	}
	var got []string
	for _, row := range result.Samples.ChallengeResults {
		if row.Source != "challenge" {
			t.Fatal(row)
		}
		got = append(got, row.Agreement)
	}
	if !slices.Equal(got, []string{"all_agree", "original_challenger", "candidate_challenger", "all_differ", "original_candidate", "unsure"}) {
		t.Fatal(got)
	}
}

func TestChallengeStringValues(t *testing.T) {
	r, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if err = r.WriteFile("go.mod", []byte("module demo\ngo 1.25\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = r.WriteFile("echo.go", []byte("package demo\n// Echo returns its input.\nfunc Echo(s string) string {return s}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := project.Scan(r)
	if err != nil {
		t.Fatal(err)
	}
	s, err = project.Save(r, s)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	for k, n := range s.Project.Nodes {
		if n.Name == "Echo" {
			id = k
		}
	}
	ctx := context.Background()
	_, err = GenerateChallenge(ctx, r, &s, id, func(string, string) (string, error) {
		return `[{"input":"unsure","expected":"unsure"},{"input":"\n\u0000\"","expected":"\n\u0000\""},{"input":"","expected":""}]`, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := Run(ctx, r, "verify", Request{TreeID: s.Project.ID, Node: id, Revision: s.Project.Nodes[id].Revision, Candidate: "func Echo(s string) string {return s}"}, nil)
	if err != nil || rep.Verified == "" || rep.Samples.AgreementCounts["all_agree"] != 3 || rep.Samples.ChallengeResults[0].Expected != `"unsure"` {
		t.Fatal(rep, err)
	}
}
