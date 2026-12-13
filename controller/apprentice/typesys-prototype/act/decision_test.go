package act

import (
	"strings"
	"testing"

	"go.starlark.net/starlark"
)

func TestDecisionCitesOnlyWholeToolResults(t *testing.T) {
	result := map[string]any{"argv": []any{"conversion", "tests", ".", "abc"}, "exit": 0, "findings": []any{"observed"}}
	d := intentDraft{run: &run{f: &Frame{Held: map[int]any{1: result, 2: "authored", 3: result}}}}
	for _, v := range []starlark.Value{starlark.String("$3"), heldHandle(1, result), heldHandle(2, "authored"), heldHandle(4, result), &Handle{parts: []part{{addr: "$3.findings"}}}} {
		if _, err := d.cite(v); err == nil {
			t.Fatalf("accepted %s", v)
		}
	}
	citation, err := d.cite(heldHandle(3, result))
	if err != nil {
		t.Fatal(err)
	}
	result["findings"] = nil
	if citation["ref"] != "$3" || citation["tool"] != "conversion.tests" || !strings.Contains(citation["snapshot"], "observed") {
		t.Fatal(citation)
	}
}
