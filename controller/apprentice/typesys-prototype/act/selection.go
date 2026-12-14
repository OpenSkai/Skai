package act

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.starlark.net/starlark"
)

// Selection controls only the model projection. Held observations and the
// human's snapshot keep the original values and addresses.
type Selection struct {
	LocalInspection bool
	OnDemand        bool
	NativeGo        bool
	Hint            string
	Suites          map[string][]string
	RuntimeVersion  string
	Legacy          bool
	Ergonomics      bool
	IntentReview    bool
	operands        map[string]int
	visible         int
	Focus           string
	hidden          map[int]bool
	pages           []any
	bytes           int
}

const pageBytes = 8192

func (s *Selection) begin() {
	s.Hint = ""
	s.hidden = map[int]bool{}
	s.pages = nil
	s.bytes = 0
	s.visible = 0
}

func (s *Selection) hide(h *Handle) {
	for _, p := range h.parts {
		if strings.HasPrefix(p.addr, "$") {
			root, _, _ := strings.Cut(p.addr[1:], ".")
			root, _, _ = strings.Cut(root, "[")
			if n, err := strconv.Atoi(root); err == nil {
				s.hidden[n] = true
			}
		}
	}
}

func (s *Selection) Project(n int, v any) any {
	if record, ok := v.(map[string]any); ok && record["verdict"] != nil && !s.hidden[n] {
		summary := map[string]any{"verdict": record["verdict"], "has_evidence": record["offset"] != -1}
		if reason, ok := record["reason"].(string); ok && reason != "" {
			summary["reason"] = reason
		}
		return summary
	}
	if s.Legacy {
		return s.originalProjection(n, v)
	}
	raw, _ := ModelJSON(v)
	if !s.hidden[n] && len(raw) <= pageBytes-s.visible {
		s.visible += len(raw)
		return v
	}
	summary := map[string]any{"hidden": true, "json_bytes": len(raw)}
	switch x := v.(type) {
	case string:
		summary["bytes"] = len(x)
	case map[string]any:
		if exit, ok := x["exit"]; ok {
			summary["exit"] = exit
		}
		if nodes, ok := x["nodes"].([]any); ok {
			summary["nodes"] = len(nodes)
		}
		if output, ok := x["stdout"].(string); ok {
			summary["bytes"] = len(output)
			summary["lines"] = lineCount(output)
		}
	}
	return summary
}
func (s *Selection) Pages() []any { return s.pages }

func (r *run) selectValue(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var value starlark.Value
	start, count := 0, 40
	offset := 0
	maxChars := pageBytes
	metadataOnly := false
	if b.Name() == "inspect" {
		params := []any{"value", &value, "start?", &start, "count?", &count, "offset?", &offset}
		if !r.f.Selection.Legacy {
			params = append(params, "max_chars?", &maxChars, "metadata_only?", &metadataOnly)
		}
		if err := starlark.UnpackArgs("inspect", args, kw, params...); err != nil {
			return nil, err
		}
	} else if err := starlark.UnpackPositionalArgs("hold", args, kw, 1, &value); err != nil {
		return nil, err
	}
	s := r.f.Selection
	var data any
	var ref string
	if s.LocalInspection && b.Name() == "inspect" {
		ref = "local"
		switch v := value.(type) {
		case *Handle:
			s.hide(v)
			data, ref = v.value(), v.String()
		case *starlark.List, starlark.Tuple:
			seq := v.(starlark.Indexable)
			data = localSequence{seq, s}
			// Suppress automatic output even for handles outside the requested page.
			allHandles := seq.Len() > 0
			for i := 0; i < seq.Len(); i++ {
				if h, ok := seq.Index(i).(*Handle); ok {
					s.hide(h)
				} else {
					allHandles = false
				}
			}
			if allHandles {
				ref = "selection"
			}
		default:
			remaining := 4096
			data = s.inspectValue(value, &remaining, 0)
		}
	} else {
		switch value.(type) {
		case *starlark.List, starlark.Tuple:
			hs, err := handles(b.Name(), "value", value)
			if err != nil {
				return nil, err
			}
			values := make([]any, len(hs))
			for i, h := range hs {
				s.hide(h)
				values[i] = h.value()
			}
			data = values
			ref = "selection"
		default:
			h, err := r.argument(b.Name(), 0, value)
			if err != nil {
				return nil, err
			}
			s.hide(h)
			data = h.value()
			ref = h.String()
			value = h
		}
	}
	if b.Name() == "hold" {
		return value, nil
	}
	if start < 0 || offset < 0 || count < 1 {
		return nil, fmt.Errorf("inspect needs a nonnegative start and offset and positive count")
	}
	if s.Legacy {
		return s.originalPage(value, data, ref, start, count, offset)
	}
	if maxChars < 1 {
		return nil, fmt.Errorf("max_chars must be positive")
	}
	if err := s.page(data, ref, start, count, offset, maxChars, metadataOnly); err != nil {
		return nil, err
	}
	return value, nil
}

func (r *run) focus(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var v starlark.Value = starlark.String(".")
	if err := starlark.UnpackArgs("focus", args, kw, "path?", &v); err != nil {
		return nil, err
	}
	path, err := scalar(v)
	if err != nil {
		return nil, err
	}
	if !filepath.IsLocal(path) {
		return nil, fmt.Errorf("focus requires a workspace-relative path")
	}
	r.f.Selection.Focus = filepath.Clean(path)
	return starlark.None, nil
}

func scalar(v starlark.Value) (string, error) {
	if h, ok := v.(*Handle); ok {
		return text(h.value()), nil
	}
	if s, ok := starlark.AsString(v); ok {
		return s, nil
	}
	return "", fmt.Errorf("expected a handle or string")
}

// These effects use the same synchronous boundary and trace as an executable.
// Judge input is never echoed into the returned record's argv.
func (r *run) selectionEffect(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	if r.calls >= MaxCalls {
		return nil, fmt.Errorf("program call limit reached")
	}
	name := b.Name()
	var argv []string
	var source, origin string
	if name == "tree" {
		var v starlark.Value = starlark.String("")
		if err := starlark.UnpackArgs(name, args, kw, "query?", &v); err != nil {
			return nil, err
		}
		query, err := scalar(v)
		if err != nil {
			return nil, err
		}
		argv = []string{name, r.f.Selection.Focus, query}
	} else {
		var input, criterion starlark.Value
		if err := starlark.UnpackArgs(name, args, kw, "context", &input, "goal", &criterion); err != nil {
			return nil, err
		}
		h, err := r.argument(name, 0, input)
		if err != nil {
			return nil, err
		}
		goal, err := scalar(criterion)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(goal) == "" {
			return nil, fmt.Errorf("judge requires a goal")
		}
		r.f.Selection.hide(h)
		source = text(h.value())
		origin = h.parts[0].origin
		argv = []string{name, h.String(), goal, source}
	}
	step := "final: " + name + " " + argv[1]
	result, err := r.call(step, argv, nil)
	if err != nil {
		return nil, err
	}
	output, _ := result["stdout"].(string)
	if name == "tree" {
		var nodes []any
		if result["exit"] == 0 {
			if r.f.Selection.IntentReview {
				var page map[string]any
				if err := json.Unmarshal([]byte(output), &page); err != nil {
					return nil, fmt.Errorf("invalid project snapshot")
				}
				var ok bool
				if nodes, ok = page["nodes"].([]any); !ok {
					return nil, fmt.Errorf("missing project nodes")
				}
				for _, k := range []string{"tree_id", "revision", "branch", "head", "imported"} {
					result[k] = page[k]
				}
			} else if err := json.Unmarshal([]byte(output), &nodes); err != nil {
				return nil, fmt.Errorf("invalid project response")
			}
		}
		delete(result, "stdout")
		result["nodes"] = nodes
		h := r.arrive(step, result)
		if result["exit"] == 0 {
			r.f.Selection.hide(h)
		}
		return h, nil
	}
	verdict, start := ValidateVerdict(output, source, result["exit"] == 0)
	if !r.f.Selection.Ergonomics && verdict.Verdict == "unsure" {
		verdict.Evidence = ""
		start = -1
	}
	record := map[string]any{"verdict": verdict.Verdict, "context": argv[1], "goal": argv[2], "evidence": verdict.Evidence, "offset": start, "origin": origin}
	if r.f.Selection.Ergonomics {
		record["reason"] = verdict.Reason
	}
	return r.arrive(step, record), nil
}

type Judgment struct {
	Reason   string `json:"reason,omitempty"`
	Verdict  string `json:"verdict"`
	Evidence string `json:"evidence"`
}

// ValidateVerdict locates a literal byte span in the input, never trusting a model-supplied address.
func ValidateVerdict(output, source string, success bool) (Judgment, int) {
	invalid := Judgment{Verdict: "unsure", Reason: "invalid_response"}
	if !success {
		return Judgment{Verdict: "unsure", Reason: "execution_error"}, -1
	}
	var verdict Judgment
	if json.Unmarshal([]byte(output), &verdict) != nil {
		return invalid, -1
	}
	switch verdict.Verdict {
	case "unsure":
		switch verdict.Reason {
		case "insufficient_evidence", "conflicting_evidence", "ambiguous_goal":
		default:
			return invalid, -1
		}
		if verdict.Evidence == "" {
			return verdict, -1
		}
	case "satisfied", "unsatisfied":
		verdict.Reason = ""
	default:
		return invalid, -1
	}
	start := strings.Index(source, verdict.Evidence)
	if start < 0 || strings.TrimSpace(verdict.Evidence) == "" || len(verdict.Evidence) > 1024 || !utf8.ValidString(verdict.Evidence) {
		return invalid, -1
	}
	return verdict, start
}

// proposeIntent copies the base identities from an observed tree row. No
// filesystem access or new executable authority is needed to draft a change.
func (r *run) proposeIntent(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var row, goal starlark.Value
	if err := starlark.UnpackArgs("propose_intent", args, kw, "node", &row, "text", &goal); err != nil {
		return nil, err
	}
	draft, err := r.intentChange(row, goal)
	if err != nil {
		return nil, err
	}
	if slices.Contains(r.f.Selection.Suites["conversion"], "pending") {
		d := &intentDraft{run: r, changes: []map[string]any{draft}}
		return d.publish("Revise intent for " + fmt.Sprint(draft["name"]))
	}
	n := r.f.Next
	r.f.Next++
	r.f.Held[n] = draft
	if r.f.Authored == nil {
		r.f.Authored = map[int]string{}
	}
	r.f.Authored[n] = r.f.Author
	return heldHandle(n, draft), nil
}
func (r *run) intentChange(row, goal starlark.Value) (map[string]any, error) {
	draft, err := r.treeChange(row)
	if err != nil {
		return nil, err
	}
	text, err := scalar(goal)
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(text) == "" || text == draft["previous"] {
		return nil, fmt.Errorf("provide a new nonempty intent")
	}
	draft["goal"] = text
	return draft, nil
}
func (r *run) treeChange(row starlark.Value) (map[string]any, error) {
	h, err := handleArg("propose_intent", 0, row)
	if err != nil {
		return nil, err
	}
	p, err := h.whole()
	if err != nil {
		return nil, err
	}
	root, _, found := strings.Cut(p.addr, ".nodes[")
	level, err := strconv.Atoi(strings.TrimPrefix(root, "$"))
	tree, _ := r.f.Held[level].(map[string]any)
	node, _ := p.v.(map[string]any)
	if !found || err != nil || tree["tree_id"] == nil || node["revision"] == nil || node["id"] == nil {
		return nil, fmt.Errorf("use a node from a fresh tools.tree() result")
	}
	if tree["imported"] != true {
		return nil, fmt.Errorf("import the project in Plan before proposing intents")
	}
	draft := map[string]any{"type": "intent_proposal", "treeID": tree["tree_id"], "treeRevision": tree["revision"], "branch": tree["branch"], "head": tree["head"], "node": node["id"], "name": node["name"], "revision": node["revision"], "previous": node["intent"]}
	return draft, nil
}
