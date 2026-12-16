package act

import (
	"fmt"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// The run is session.current, so a saved alias follows the current program.
type runtimeInfo struct{ r *run }

func (*runtimeInfo) String() string        { return "runtime" }
func (*runtimeInfo) Type() string          { return "runtime" }
func (*runtimeInfo) Freeze()               {}
func (*runtimeInfo) Truth() starlark.Bool  { return true }
func (*runtimeInfo) Hash() (uint32, error) { return 0, fmt.Errorf("unhashable: runtime") }
func (v *runtimeInfo) AttrNames() []string {
	if v.r.f.Selection.OnDemand {
		return []string{"cwd", "focus", "limits", "native_go", "remaining_calls", "version"}
	}
	if v.r.f.Selection.RuntimeVersion == "" {
		return []string{"remaining_calls"}
	}
	return []string{"remaining_calls", "version"}
}
func (v *runtimeInfo) Attr(name string) (starlark.Value, error) {
	if s := v.r.f.Selection; s.OnDemand {
		switch name {
		case "version":
			return starlark.String(s.RuntimeVersion), nil
		case "cwd":
			return starlark.String(v.r.f.WorkingDirectory), nil
		case "focus":
			return starlark.String(s.Focus), nil
		case "native_go":
			return starlark.Bool(s.NativeGo), nil
		case "limits":
			return starlarkstruct.FromStringDict(starlark.String("limits"), starlark.StringDict{
				"calls": starlark.MakeInt(MaxCalls), "program_bytes": starlark.MakeInt(MaxText), "steps": starlark.MakeInt(MaxSteps),
				"inspect_bytes": starlark.MakeInt(pageBytes), "hold_bytes": starlark.MakeInt(MaxHeldBytes),
				"notifications": starlark.MakeInt(MaxNotifications), "notify_chars": starlark.MakeInt(MaxNotificationChars), "find_hits": starlark.MakeInt(maxFindHits),
			}), nil
		}
	}
	if name == "version" && v.r.f.Selection.RuntimeVersion != "" {
		return starlark.String(v.r.f.Selection.RuntimeVersion), nil
	}
	if name == "remaining_calls" {
		return starlark.MakeInt(MaxCalls - v.r.calls), nil
	}
	return nil, nil
}

const maxFindHits = 100

// Keep the actual source addresses for evidence and path operands.
type searchHit struct{ match, context *Handle }

func (r *run) find(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var input, pattern starlark.Value
	var radius, start int
	var fold bool
	if err := starlark.UnpackArgs("find", args, kw, "value", &input, "pattern", &pattern, "context?", &radius, "ignore_case?", &fold, "start?", &start); err != nil {
		return nil, err
	}
	h, err := handleArg("find", 0, input)
	if err != nil {
		return nil, err
	}
	p, err := h.whole()
	if err != nil {
		return nil, err
	}
	source, ok := p.v.(string)
	if !ok {
		return nil, fmt.Errorf("find requires held text, e.g. result.stdout")
	}
	needle, err := scalar(pattern)
	if err != nil {
		return nil, err
	}
	if needle == "" || strings.Contains(needle, "\n") || radius < 0 || start < 0 {
		return nil, fmt.Errorf("find requires a nonempty single-line pattern and nonnegative context and start")
	}
	if fold {
		needle = strings.ToLower(needle)
	}
	r.f.Selection.hide(h)
	// Use byte offsets so overlapping windows share the original text.
	starts := make([]int, 0, strings.Count(source, "\n")+1)
	for pos := 0; pos < len(source); {
		starts = append(starts, pos)
		end := strings.IndexByte(source[pos:], '\n')
		if end < 0 {
			break
		}
		pos += end + 1
	}
	span := func(lo, hi int) *Handle {
		end := len(source)
		if hi < len(starts) {
			end = starts[hi]
		}
		value := strings.TrimSuffix(source[starts[lo]:end], "\n")
		addr := fmt.Sprintf("%s[%d]", p.addr, lo+1)
		if hi > lo+1 {
			addr = fmt.Sprintf("%s[%d:%d]", p.addr, lo+1, hi)
		}
		return &Handle{[]part{{addr: addr, origin: p.origin, v: value}}}
	}
	var hits []starlark.Value
	for i := start; i < len(starts) && len(hits) < maxFindHits; i++ {
		end := len(source)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		line := strings.TrimSuffix(source[starts[i]:end], "\n")
		if fold {
			line = strings.ToLower(line)
		}
		if !strings.Contains(line, needle) {
			continue
		}
		lo, hi := max(0, i-radius), i+1+min(radius, len(starts)-i-1)
		hit := &searchHit{span(i, i+1), span(lo, hi)}
		data := map[string]any{"index": i, "line": i + 1, "match": hit.match.value()}
		hits = append(hits, &Handle{[]part{{addr: fmt.Sprintf("%s.find[%d]", p.addr, i+1), v: data, origin: p.origin, hit: hit}}})
	}
	return starlark.NewList(hits), nil
}
