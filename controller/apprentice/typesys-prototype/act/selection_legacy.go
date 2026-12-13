package act

import (
	"encoding/json"
	"fmt"
	"go.starlark.net/starlark"
)

// The original Think image replays the exact model inputs stored in old journals.
func (s *Selection) originalProjection(n int, v any) any {
	if !s.hidden[n] {
		return v
	}
	raw, _ := json.Marshal(v)
	summary := map[string]any{"hidden": true, "bytes": len(raw)}
	if m, ok := v.(map[string]any); ok {
		if exit, ok := m["exit"]; ok {
			summary["exit"] = exit
		}
		if nodes, ok := m["nodes"].([]any); ok {
			summary["nodes"] = len(nodes)
		}
		if output, ok := m["stdout"].(string); ok {
			summary["lines"] = len(items(output))
		}
	}
	return summary
}

func (s *Selection) originalPage(value starlark.Value, data any, ref string, start, count, offset int) (starlark.Value, error) {
	var entries []any
	switch data.(type) {
	case string, []any:
		entries = items(data)
	default:
		entries = []any{data}
	}
	if start > len(entries) {
		return nil, fmt.Errorf("inspect start past %d items", len(entries))
	}
	if len(s.pages) >= 32 || s.bytes >= pageBytes {
		return nil, fmt.Errorf("inspection budget reached; continue in the next program")
	}
	// A minified file may be a single line longer than the page budget.
	if start < len(entries) {
		line, ok := entries[start].(string)
		if offset > 0 && !ok {
			return nil, fmt.Errorf("offset requires text")
		}
		if ok && (offset > 0 || len(line) > pageBytes/6) {
			chars := []rune(line)
			if offset > len(chars) {
				return nil, fmt.Errorf("offset past end of line")
			}
			chars = chars[offset:]
			raw, _ := json.Marshal(string(chars))
			if offset > 0 || len(raw) > pageBytes {
				remaining := pageBytes - s.bytes
				size := min(len(chars), remaining)
				for size > 0 {
					raw, _ = json.Marshal(string(chars[:size]))
					if len(raw) <= remaining {
						break
					}
					size = size / 2
				}
				if size == 0 && len(chars) > 0 {
					return nil, fmt.Errorf("inspection budget reached; continue in the next program")
				}
				s.bytes += len(raw)
				page := map[string]any{"ref": ref, "start": start, "offset": offset, "total": len(entries), "items": []string{string(chars[:size])}}
				if size < len(chars) {
					page["next"] = start
					page["next_offset"] = offset + size
				} else if start+1 < len(entries) {
					page["next"] = start + 1
				}
				s.pages = append(s.pages, page)
				return value, nil
			}
		}
	}
	page := []any{}
	for _, entry := range entries[start : start+min(count, len(entries)-start)] {
		raw, err := json.Marshal(entry)
		if err != nil {
			return nil, err
		}
		if len(raw) > pageBytes-s.bytes {
			break
		}
		s.bytes += len(raw)
		page = append(page, entry)
	}
	result := map[string]any{"ref": ref, "start": start, "total": len(entries), "items": page}
	if next := start + len(page); next < len(entries) {
		result["next"] = next
		if next == start {
			result["hint"] = "select a smaller field or inspect in a fresh program"
		}
	}
	s.pages = append(s.pages, result)
	return value, nil
}
