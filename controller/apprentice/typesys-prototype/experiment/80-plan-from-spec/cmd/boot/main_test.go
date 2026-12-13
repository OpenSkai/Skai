package main

import (
	"bytes"
	"encoding/json"
	plan "skyra/typesys-prototype/experiment/80-plan-from-spec"
	"strings"
	"testing"
)

func TestInspect(t *testing.T) {
	const tree = `goal: Gather notes
image: think
directory: missing
executables: [ls]
children:
  - goal: Find files
    image: act
    directory: missing/archive
    executables: [ls]`
	var out bytes.Buffer
	if err := inspect(strings.NewReader(tree), &out); err != nil {
		t.Fatal(err)
	}
	var decoded plan.Tree
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil || decoded.Image != "think" || len(decoded.Children) != 1 || decoded.Children[0].Directory != "missing/archive" {
		t.Fatal(err, out.String())
	}
	out.Reset()
	if err := inspect(strings.NewReader(strings.Replace(tree, "missing/archive", "../escape", 1)), &out); err == nil || out.Len() > 0 {
		t.Fatal("invalid plan was previewed")
	}
}
