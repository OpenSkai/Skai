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
	records   []map[string]any
	work      map[string]*draftWork
	published bool
}

func (r *run) newDraft(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if err := starlark.UnpackArgs("draft", args, kw); err != nil {
		return nil, err
	}
	d := &intentDraft{run: r}
	for _, op := range r.f.Selection.Suites["conversion"] {
		if op == "draft_revision" {
			d.work = map[string]*draftWork{}
		}
	}
	return d, nil
}
func (d *intentDraft) String() string {
	return fmt.Sprintf("draft(%d changes, published=%t)", len(d.changes), d.published)
}
func (d *intentDraft) Type() string          { return "intent_draft" }
func (d *intentDraft) Freeze()               {}
func (d *intentDraft) Truth() starlark.Bool  { return true }
func (d *intentDraft) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable draft") }
func (d *intentDraft) AttrNames() []string {
	names := []string{"set_intent", "include", "decision", "propose"}
	if d.work != nil {
		names = append(names, "challenge", "reconstruct", "verify", "compatibility", "allow_change")
	}
	return names
}
func (d *intentDraft) Attr(name string) (starlark.Value, error) {
	for _, op := range d.AttrNames() {
		if name == op {
			return starlark.NewBuiltin(name, d.apply), nil
		}
	}
	return nil, nil
}
func (d *intentDraft) apply(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if d.published {
		return nil, fmt.Errorf("draft already proposed")
	}
	switch b.Name() {
	case "allow_change":
		return d.allow(args, kw)
	case "challenge", "reconstruct", "verify", "compatibility":
		return d.step(b.Name(), args, kw)
	}
	if b.Name() == "decision" {
		return d.decision(args, kw)
	}
	if b.Name() == "include" {
		var v starlark.Value
		if err := starlark.UnpackArgs("include", args, kw, "candidate", &v); err != nil {
			return nil, err
		}
		h, err := handleArg("include", 0, v)
		if err != nil {
			return nil, err
		}
		ref, m, err := d.run.candidate(h, "include")
		if err != nil {
			return nil, err
		}
		change := map[string]any{"ref": ref}
		for _, k := range []string{"tree_id", "branch", "head", "node", "revision", "candidate"} {
			change[k] = m[k]
		}
		for i, c := range d.changes {
			if c["ref"] == nil {
				return nil, fmt.Errorf("use separate drafts for intents and implementations")
			}
			if c["node"] == change["node"] {
				delete(d.work, change["node"].(string))
				d.changes[i] = change
				return starlark.None, nil
			}
		}
		d.changes = append(d.changes, change)
		return starlark.None, nil
	}
	if b.Name() == "set_intent" {
		if len(d.changes) > 0 && d.changes[0]["ref"] != nil {
			return nil, fmt.Errorf("use separate drafts for intents and implementations")
		}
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
				delete(d.work, change["node"].(string))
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
	return d.publish(message)
}
func (d *intentDraft) publish(message string) (starlark.Value, error) {
	if len(d.changes) == 0 || strings.TrimSpace(message) == "" {
		return nil, fmt.Errorf("provide changes and a commit message")
	}
	payload := map[string]any{"message": message}
	if len(d.records) > 0 {
		payload["decisions"] = d.records
	}
	if len(d.work) > 0 {
		items, err := d.implementations()
		if err != nil {
			return nil, err
		}
		payload["implementations"] = items
		payload["focus"] = d.run.f.Selection.Focus
	} else if d.changes[0]["ref"] != nil {
		payload["implementations"] = d.changes
		payload["focus"] = d.run.f.Selection.Focus
	} else {
		for _, k := range []string{"treeID", "treeRevision", "head", "branch"} {
			payload[k] = d.changes[0][k]
		}
		var edits []map[string]any
		for _, c := range d.changes {
			edits = append(edits, map[string]any{"node": c["node"], "revision": c["revision"], "goal": c["goal"]})
		}
		payload["changes"] = edits
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	v, err := d.run.discover([]string{"conversion", "propose", string(raw)}, true)
	if err == nil {
		result, _ := v.(*Handle).value().(map[string]any)
		d.published = result["id"] != nil
		if d.published {
			d.run.f.Selection.Hint = ""
		}
	}
	return v, err
}
