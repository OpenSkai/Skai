// Code ported from the prototype conversion chain. See service.go.
package conversion

import (
	"encoding/json"
	"os"
	"slices"

	"skyra/system/image/studio/act"
	project "skyra/system/runtime/project"
	reconstruction "skyra/system/runtime/reconstruction/native"
)

func (e *Service) reconstruct(req act.Exec) act.Observation {
	a := req.Argv
	fail := func(message string) act.Observation { return act.Observation{Exit: 1, Stderr: message} }
	if req.FlagCount != 0 || len(a) != 4 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return fail("reconstruct requires a node and tree read grants")
	}
	s, rows, err := e.Rows(a[2], "")
	if err != nil {
		return fail(err.Error())
	}
	if s.Base == "" {
		return fail("import the project in Plan first")
	}
	for _, row := range rows {
		if row.ID != a[3] {
			continue
		}
		root, err := os.OpenRoot(e.Node.Directory)
		if err != nil {
			return fail(err.Error())
		}
		defer root.Close()
		n := s.Project.Nodes[row.ID]
		if reason := reconstruction.IneligibleReason(root, s, row.ID); reason != "" {
			return fail(reason + ". Use tools.conversion.candidates() for eligible Go functions in focus")
		}
		original, err := project.Source(root, s.Project.Implementations[n.Implementation], "")
		if err != nil {
			return fail(err.Error())
		}
		q := reconstruction.Request{TreeID: s.Project.ID, Branch: s.Branch, Head: s.Head, Node: row.ID, Revision: n.Revision}
		report, err := reconstruction.Run(e.Context, root, "reconstruct", q, e.Generate)
		if err != nil {
			return fail(err.Error())
		}
		e.RefreshEvidence()
		raw, err := json.Marshal(map[string]any{"candidate_sha256": report.CandidateSHA, "intent_source": row.IntentSource, "intent_reviewed": report.Reviewed, "warning": report.Warning, "type": "reconstruction", "tree_id": q.TreeID, "branch": q.Branch, "head": q.Head, "node": q.Node, "revision": q.Revision, "name": row.Name, "path": row.Path, "intent": row.Intent, "original": original, "candidate": report.Candidate, "status": "generated"})
		if err != nil {
			return fail(err.Error())
		}
		return act.Observation{Stdout: string(raw)}
	}
	return fail("node unavailable in this focus, query tools.conversion.candidates()")
}

func (e *Service) verify(req act.Exec) act.Observation {
	a := req.Argv
	fail := func(message string) act.Observation { return act.Observation{Exit: 1, Stderr: message} }
	if !e.Native {
		return fail("Native Go is off. The human can enable it beside the Think composer.")
	}
	if req.FlagCount != 0 || len(a) != 5 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return fail("expected a held candidate and tree read grants")
	}
	var in struct {
		TreeID                                            string `json:"tree_id"`
		Node, Revision, Branch, Head, Candidate, Verified string
		Checks                                            []reconstruction.Check
		Samples                                           *reconstruction.Samples
	}
	if json.Unmarshal([]byte(a[4]), &in) != nil || in.Candidate == "" || (a[1] == "build" && in.Verified == "") {
		return fail("missing candidate or verification")
	}
	s, rows, err := e.Rows(a[2], "")
	if err != nil {
		return fail(err.Error())
	}
	for _, row := range rows {
		if row.ID != in.Node {
			continue
		}
		q := reconstruction.Request{TreeID: in.TreeID, Branch: in.Branch, Head: in.Head, Node: in.Node, Revision: in.Revision, Candidate: in.Candidate, Verified: in.Verified}
		if !q.Reusable(s) {
			return fail("stale candidate, read the current tree and reconstruct again")
		}
		if a[1] == "build" && in.Head != s.Head {
			return fail("checkout changed, verify this candidate again before building")
		}
		root, err := os.OpenRoot(e.Node.Directory)
		if err != nil {
			return fail(err.Error())
		}
		defer root.Close()
		n := s.Project.Nodes[row.ID]
		original, err := project.Source(root, s.Project.Implementations[n.Implementation], "")
		if err != nil {
			return fail(err.Error())
		}

		report, err := reconstruction.Run(e.Context, root, a[1], q, nil)
		if err != nil {
			return fail(err.Error())
		}
		e.RefreshEvidence()
		status := report.VerificationOutcome()
		if a[1] == "build" {
			status = "built"
			report.Checks = in.Checks

		}
		raw, err := json.Marshal(map[string]any{"candidate_sha256": report.CandidateSHA, "intent_source": report.Source, "intent_reviewed": report.Reviewed, "warning": report.Warning, "samples": report.Samples, "counterexample": report.Counterexample, "type": "reconstruction", "tree_id": q.TreeID, "branch": q.Branch, "head": report.Head, "node": q.Node, "revision": q.Revision, "name": row.Name, "path": row.Path, "intent": row.Intent, "original": original, "candidate": report.Candidate, "status": status, "checks": report.Checks, "verified": report.Verified, "binary": report.Binary, "version": report.Version, "input_ref": a[3]})
		if err != nil {
			return fail(err.Error())
		}
		return act.Observation{Stdout: string(raw)}
	}
	return fail("candidate is outside the current focus, check the node and focus")
}

func (e *Service) samples(req act.Exec) act.Observation {
	a := req.Argv
	if len(a) >= 2 && a[0] == "conversion" && a[1] == "samples" {
		if len(a) != 3 || req.FlagCount != 0 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
			return act.Observation{Exit: 1, Stderr: "samples takes no arguments and requires tree read grants"}
		}
		data, err := json.Marshal(reconstruction.SamplePlan())
		if err != nil {
			return act.Observation{Exit: 1, Stderr: err.Error()}
		}
		return act.Observation{Stdout: string(data)}
	}
	return act.Observation{Exit: 1, Stderr: "unknown or ungranted operation"}
}

func (e *Service) challenge(req act.Exec) act.Observation {
	a := req.Argv
	fail := func(msg string) act.Observation { return act.Observation{Exit: 1, Stderr: msg} }
	if len(a) != 4 || req.FlagCount != 0 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return fail("challenge requires a node and tree read grants")
	}
	s, rows, err := e.Rows(a[2], "")
	if err != nil {
		return fail(err.Error())
	}
	for _, row := range rows {
		if row.ID != a[3] {
			continue
		}
		root, err := os.OpenRoot(e.Node.Directory)
		if err != nil {
			return fail(err.Error())
		}
		defer root.Close()
		suite, err := reconstruction.GenerateChallenge(e.Context, root, s, row.ID, e.GenerateInputs)
		if err != nil {
			return fail(err.Error())
		}
		raw, err := json.Marshal(map[string]any{"type": "challenge", "node": row.ID, "name": row.Name, "revision": row.Revision, "inputs": suite.Inputs, "cases": suite.Cases, "challenge_sha256": suite.Hash})
		if err != nil {
			return fail(err.Error())
		}
		return act.Observation{Stdout: string(raw)}
	}
	return fail("node unavailable in this focus, query tools.conversion.candidates()")
}
