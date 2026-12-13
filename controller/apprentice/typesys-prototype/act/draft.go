package act

import (
	"encoding/json"
	"fmt"
	"strings"

	"go.starlark.net/starlark"
)

// A draft is local to the conversation. Only publication crosses the effect boundary.
type intentDraft struct {
	run       *run
	changes   []map[string]any
	published bool
}

func (r *run) newDraft(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if err := starlark.UnpackArgs("draft", args, kw); err != nil {
		return nil, err
	}
	return &intentDraft{run: r}, nil
}
func (d *intentDraft) String() string {
	return fmt.Sprintf("draft(%d changes, published=%t)", len(d.changes), d.published)
}
func (d *intentDraft) Type() string          { return "intent_draft" }
func (d *intentDraft) Freeze()               {}
func (d *intentDraft) Truth() starlark.Bool  { return true }
func (d *intentDraft) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable draft") }
func (d *intentDraft) AttrNames() []string   { return []string{"set_intent", "propose"} }
func (d *intentDraft) Attr(name string) (starlark.Value, error) {
	switch name {
	case "set_intent", "propose":
		return starlark.NewBuiltin(name, d.apply), nil
	}
	return nil, nil
}
func (d *intentDraft) apply(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if d.published {
		return nil, fmt.Errorf("draft already proposed")
	}
	if b.Name() == "set_intent" {
		var row, goal starlark.Value
		if err := starlark.UnpackArgs(b.Name(), args, kw, "node", &row, "text", &goal); err != nil {
			return nil, err
		}
		change, err := d.run.intentChange(row, goal)
		if err != nil {
			return nil, err
		}
		for i, c := range d.changes {
			if c["treeID"] != change["treeID"] || c["treeRevision"] != change["treeRevision"] || c["branch"] != change["branch"] || c["head"] != change["head"] {
				return nil, fmt.Errorf("use rows from one tree revision")
			}
			if c["node"] == change["node"] {
				d.changes[i] = change
				return starlark.None, nil
			}
		}
		d.changes = append(d.changes, change)
		return starlark.None, nil
	}
	var message string
	if err := starlark.UnpackArgs(b.Name(), args, kw, "message", &message); err != nil {
		return nil, err
	}
	if len(d.changes) == 0 || strings.TrimSpace(message) == "" {
		return nil, fmt.Errorf("provide changes and a commit message")
	}
	payload := map[string]any{"message": message}
	for _, k := range []string{"treeID", "treeRevision", "head", "branch"} {
		payload[k] = d.changes[0][k]
	}
	var edits []map[string]any
	for _, c := range d.changes {
		edits = append(edits, map[string]any{"node": c["node"], "revision": c["revision"], "goal": c["goal"]})
	}
	payload["changes"] = edits
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	v, err := d.run.discover([]string{"conversion", "propose", string(raw)}, true)
	if err == nil {
		result, _ := v.(*Handle).value().(map[string]any)
		d.published = result["id"] != nil
	}
	return v, err
}
