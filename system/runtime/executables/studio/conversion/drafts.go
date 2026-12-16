// Code ported from the prototype conversion chain. See service.go.
package conversion

import (
	"encoding/json"
	"os"
	"slices"
	"strings"

	"skyra/system/image/studio/act"
	project "skyra/system/runtime/project"
	reconstruction "skyra/system/runtime/reconstruction/native"
)

func (e *Service) draft(req act.Exec) act.Observation {
	a := req.Argv
	fail := func(msg string) act.Observation { return act.Observation{Exit: 1, Stderr: msg} }
	if len(a) != 4 || req.FlagCount != 0 || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return fail("draft requires tree read grants")
	}
	op := strings.TrimPrefix(a[1], "draft_")
	if op == "verify" && !e.Native {
		return fail("enable Native Go to verify a draft")
	}
	var input struct {
		reconstruction.Request
		project.RevisionPlan
	}
	if json.Unmarshal([]byte(a[3]), &input) != nil {
		return fail("invalid draft")
	}
	s, rows, err := e.Rows(a[2], "")
	if err != nil {
		return fail(err.Error())
	}
	for _, row := range rows {
		if row.ID != input.Node {
			continue
		}
		if !input.Reusable(s) {
			return fail("stale draft, refresh the tree")
		}
		input.Head = s.Head
		root, err := os.OpenRoot(e.Node.Directory)
		if err != nil {
			return fail(err.Error())
		}
		defer root.Close()
		ask := e.Generate
		if op == "challenge" {
			ask = e.GenerateInputs
		}
		result, err := reconstruction.DraftStep(e.Context, root, s, input.Request, input.RevisionPlan, op, ask)
		if err != nil {
			return fail(err.Error())
		}
		raw, err := json.Marshal(result)
		if err != nil {
			return fail(err.Error())
		}
		return act.Observation{Stdout: string(raw)}
	}
	return fail("draft node outside focus")
}
