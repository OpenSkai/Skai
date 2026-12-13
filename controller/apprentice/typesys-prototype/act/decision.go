package act

import (
	"encoding/json"
	"fmt"
	"go.starlark.net/starlark"
	"strconv"
	"strings"
)

func decisionItems(v starlark.Value) ([]starlark.Value, error) {
	switch v.(type) {
	case *starlark.List, starlark.Tuple:
	default:
		return nil, fmt.Errorf("expected a list or tuple")
	}
	it := starlark.Iterate(v)
	defer it.Done()
	var items []starlark.Value
	var item starlark.Value
	for it.Next(&item) {
		items = append(items, item)
	}
	if len(items) == 0 {
		return nil, fmt.Errorf("expected a nonempty list")
	}
	return items, nil
}

// Capture the held observation itself, never model-supplied evidence text.
func (d *intentDraft) cite(v starlark.Value) (map[string]string, error) {
	invalid := fmt.Errorf("cite a whole held tool result, e.g. tools.conversion.callers(row)")
	h, ok := v.(*Handle)
	if !ok {
		return nil, invalid
	}
	p, err := h.whole()
	if err != nil {
		return nil, invalid
	}
	id, err := strconv.Atoi(strings.TrimPrefix(p.addr, "$"))
	if err != nil || id <= 1 || p.addr != fmt.Sprintf("$%d", id) {
		return nil, invalid
	}
	m, _ := d.run.f.Held[id].(map[string]any)
	argv, _ := m["argv"].([]any)
	if len(argv) == 0 || m["exit"] == nil {
		return nil, invalid
	}
	tool, _ := argv[0].(string)
	if tool == "conversion" && len(argv) > 1 {
		tool += "." + fmt.Sprint(argv[1])
	}
	snapshot, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	return map[string]string{"ref": p.addr, "tool": tool, "snapshot": string(snapshot)}, nil
}

func (d *intentDraft) decision(args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var question, recommendation, reasoning, confidence string
	var options, refs, node starlark.Value
	if err := starlark.UnpackArgs("decision", args, kw, "question", &question, "alternatives", &options, "recommendation", &recommendation, "reasoning", &reasoning, "evidence", &refs, "confidence", &confidence, "node?", &node); err != nil {
		return nil, err
	}
	choices, err := decisionItems(options)
	if err != nil {
		return nil, err
	}
	alternatives := []string{}
	for _, choice := range choices {
		s, err := scalar(choice)
		if err != nil {
			return nil, err
		}
		alternatives = append(alternatives, s)
	}
	citations, err := decisionItems(refs)
	if err != nil {
		return nil, err
	}
	evidence := []map[string]string{}
	for _, v := range citations {
		c, err := d.cite(v)
		if err != nil {
			return nil, err
		}
		evidence = append(evidence, c)
	}
	record := map[string]any{"question": question, "alternatives": alternatives, "recommendation": recommendation, "reasoning": reasoning, "confidence": confidence, "evidence": evidence}
	if node != nil && node != starlark.None {
		if h, ok := node.(*Handle); ok {
			if m, ok := h.value().(map[string]any); ok {
				id, _ := m["id"].(string)
				if id == "" {
					id, _ = m["node"].(string)
				}
				node = starlark.String(id)
			}
		}
		id, err := scalar(node)
		if err != nil || id == "" {
			return nil, fmt.Errorf("expected a decision node or ID")
		}
		record["node"] = id
	}
	d.records = append(d.records, record)
	if d.work != nil {
		return &decisionRef{d, len(d.records)}, nil
	}
	return starlark.None, nil
}
