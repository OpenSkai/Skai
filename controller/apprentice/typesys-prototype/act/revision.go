package act

import (
	"encoding/json"
	"fmt"
	"strings"

	"go.starlark.net/starlark"
)

type draftWork struct {
	candidate string
	check     *Handle
	allowed   []map[string]any
}
type decisionRef struct {
	draft *intentDraft
	index int
}

func (t *decisionRef) String() string        { return fmt.Sprintf("decision(%d)", t.index) }
func (t *decisionRef) Type() string          { return "decision" }
func (t *decisionRef) Freeze()               {}
func (t *decisionRef) Truth() starlark.Bool  { return true }
func (t *decisionRef) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable decision") }

func (d *intentDraft) allow(args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var input, decision starlark.Value
	if err := starlark.UnpackArgs("allow_change", args, kw, "case", &input, "decision", &decision); err != nil {
		return nil, err
	}
	ref, ok := decision.(*decisionRef)
	if !ok || ref.draft != d {
		return nil, fmt.Errorf("use a decision from this draft")
	}
	h, err := handleArg("allow_change", 0, input)
	if err != nil {
		return nil, err
	}
	p, err := h.whole()
	if err != nil {
		return nil, err
	}
	for id, w := range d.work {
		if w.check == nil {
			continue
		}
		base, _ := w.check.whole()
		if !strings.HasPrefix(p.addr, base.addr+".changed[") {
			continue
		}
		m, _ := p.v.(map[string]any)
		key, _ := m["key"].(string)
		if key == "" {
			break
		}
		if scope := d.records[ref.index-1]["node"]; scope != nil && scope != id {
			return nil, fmt.Errorf("decision is for another node")
		}
		for _, item := range w.allowed {
			if item["key"] == key {
				item["decision"] = ref.index
				return starlark.None, nil
			}
		}
		w.allowed = append(w.allowed, map[string]any{"key": key, "decision": ref.index})
		return starlark.None, nil
	}
	return nil, fmt.Errorf("use a changed case from this draft's latest verification")
}

func (d *intentDraft) step(op string, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var row starlark.Value
	if err := starlark.UnpackArgs(op, args, kw, "node", &row); err != nil {
		return nil, err
	}
	h, err := handleArg(op, 0, row)
	if err != nil {
		return nil, err
	}
	m, _ := h.value().(map[string]any)
	id, _ := m["id"].(string)
	var c map[string]any
	for _, item := range d.changes {
		if item["node"] == id {
			c = item
			break
		}
	}
	if c == nil {
		if op == "verify" || op == "compatibility" {
			return nil, fmt.Errorf("reconstruct this node first")
		}
		if len(d.changes) > 0 && d.changes[0]["ref"] != nil {
			return nil, fmt.Errorf("include the existing candidate first")
		}
		c, err = d.run.treeChange(row)
		if err != nil {
			return nil, err
		}
		c["goal"] = c["previous"]
		d.changes = append(d.changes, c)
	}
	if c["revision"] != m["revision"] {
		return nil, fmt.Errorf("node changed since drafting")
	}
	w := d.work[id]
	if w == nil {
		w = &draftWork{}
		if c["ref"] != nil {
			w.candidate, _ = c["candidate"].(string)
			c["previous"] = m["intent"]
			c["goal"] = m["intent"]
			c["treeID"] = c["tree_id"]
		}
		d.work[id] = w
	}
	if op == "compatibility" {
		if w.check == nil {
			return nil, fmt.Errorf("verify this node first")
		}
		return w.check, nil
	}
	if op == "verify" && w.candidate == "" {
		return nil, fmt.Errorf("reconstruct this node first")
	}
	req := map[string]any{"node": id, "treeID": c["treeID"], "revision": c["revision"], "branch": c["branch"], "head": c["head"], "previous": c["previous"], "intent": c["goal"]}
	if op == "verify" {
		req["candidate"] = w.candidate
	}
	raw, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	if op != "challenge" {
		w.check = nil
		w.allowed = nil
	}
	if op == "reconstruct" {
		w.candidate = ""
	}
	value, err := d.run.discover([]string{"conversion", "draft_" + op, d.run.f.Selection.Focus, string(raw)}, true)
	if err != nil {
		return nil, err
	}
	result := value.(*Handle)
	fields, _ := result.value().(map[string]any)
	if fields["exit"] == 0 {
		switch op {
		case "challenge", "reconstruct":
			if d.run.f.Selection.OnDemand {
				d.run.f.Selection.Hint = "Testing a draft? See tools.conversion.help(\"compatibility\") before proposing a behavior change."
			}
			if op == "reconstruct" {
				w.candidate, _ = fields["candidate"].(string)
			}
		case "verify":
			w.check = result
			if fields["status"] == "divergent" && d.run.f.Selection.OnDemand {
				d.run.f.Selection.Hint = "Investigate draft.compatibility(node).changed. See tools.conversion.help(\"compatibility\") for linking intended differences to evidence."
			} else {
				d.run.f.Selection.Hint = ""
			}
		}
	}
	return value, nil
}

func (d *intentDraft) implementations() ([]map[string]any, error) {
	var out []map[string]any
	for _, c := range d.changes {
		id := c["node"].(string)
		w := d.work[id]
		if w == nil && c["ref"] != nil {
			out = append(out, c)
			continue
		}
		if w == nil || w.check == nil {
			return nil, fmt.Errorf("finish draft.verify for %s before proposing", c["name"])
		}
		p, _ := w.check.whole()
		plan := map[string]any{"previous": c["previous"], "intent": c["goal"], "allowed": w.allowed}
		out = append(out, map[string]any{"tree_id": c["treeID"], "branch": c["branch"], "head": c["head"], "revision": c["revision"], "node": id, "ref": p.addr, "candidate": w.candidate, "plan": plan})
	}
	return out, nil
}
