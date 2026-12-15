package process

import (
	"fmt"
	"go.starlark.net/starlark"
	"strings"
)

const maxFindHits = 100

// Keep the actual source addresses for evidence and path operands.
type searchHit struct{ match, context *Handle }

func (s *Session) find(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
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
