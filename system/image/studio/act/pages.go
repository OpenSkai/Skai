package act

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// ModelJSON is the wire encoding for model-facing text and page accounting.
// It is JSON sent over stdin, never embedded into HTML.
func ModelJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

// lineCount counts lines separated by LF, including empty lines. Empty text
// has zero lines. A final LF ends the last line without starting another.
func lineCount(s string) int {
	if s == "" {
		return 0
	}
	n := strings.Count(s, "\n")
	if !strings.HasSuffix(s, "\n") {
		n++
	}
	return n
}

// pageItems extracts just the requested lines even from a multi-megabyte
// observation. A final newline terminates the last line, as in Handle.lines.
func pageItems(data any, start, count int) (int, []any) {
	switch x := data.(type) {
	case localSequence:
		if start >= x.Len() {
			return x.Len(), nil
		}
		items := make([]any, min(count, x.Len()-start, pageBytes/2))
		for i := range items {
			remaining := 4096
			items[i] = x.selection.inspectValue(x.Index(start+i), &remaining, 0)
		}
		return x.Len(), items
	case string:
		total := lineCount(x)
		if start >= total {
			return total, nil
		}
		for range start {
			_, x, _ = strings.Cut(x, "\n")
		}
		out := []any{}
		for range min(count, total-start, pageBytes/2) {
			var line string
			line, x, _ = strings.Cut(x, "\n")
			out = append(out, line)
		}
		return total, out
	case []any:
		if start >= len(x) {
			return len(x), nil
		}
		return len(x), x[start : start+min(count, len(x)-start)]
	default:
		if start > 0 {
			return 1, nil
		}
		return 1, []any{data}
	}
}

// Offsets are Unicode code points. Compare actual encoded item sizes, since
// quotes, control characters and backslashes all change the JSON byte cost.
func fittingPrefix(line string, remaining, maxChars int) (string, int, int) {
	// Each code point needs at least one byte. Bound the search to one page.
	prefix := line[:min(len(line), remaining)]
	if len(prefix) < len(line) {
		for len(prefix) > 0 && !utf8.RuneStart(line[len(prefix)]) {
			prefix = prefix[:len(prefix)-1]
		}
	}
	runes := []rune(prefix)
	runes = runes[:min(len(runes), maxChars)]
	size := func(n int) int { raw, _ := ModelJSON(string(runes[:n])); return len(raw) }
	n := sort.Search(len(runes), func(i int) bool { return size(i+1) > remaining })
	return string(runes[:n]), n, size(n)
}

func (s *Selection) page(data any, ref string, start, count, offset, maxChars int, metadataOnly bool) error {
	total, entries := pageItems(data, start, count)
	if start > total {
		return fmt.Errorf("inspect start past %d items", total)
	}
	if len(s.pages) >= 32 || s.bytes >= pageBytes {
		return fmt.Errorf("inspection budget reached; continue in the next program")
	}
	result := map[string]any{"ref": ref, "start": start, "total": total}
	// Page an oversized record as deterministic JSON text. Once offset is
	// nonzero even a short final fragment must use the same representation.
	if s.LocalInspection && len(entries) > 0 {
		if _, text := entries[0].(string); !text {
			raw, err := ModelJSON(entries[0])
			if err != nil {
				return err
			}
			if offset != 0 || len(raw) > pageBytes-s.bytes || utf8.RuneCount(raw) > maxChars {
				entries = []any{string(raw)}
				result["format"] = "json_text"
			}
		}
	}
	if metadataOnly && len(entries) > 0 {
		if line, ok := entries[0].(string); ok {
			result["line_chars"] = utf8.RuneCountInString(line)
			result["line_bytes"] = len(line)
		}
	}
	if offset != 0 {
		if len(entries) == 0 {
			return fmt.Errorf("offset requires text")
		}
		line, ok := entries[0].(string)
		if !ok {
			return fmt.Errorf("offset requires text")
		}
		for range offset {
			if line == "" {
				return fmt.Errorf("offset past end of line")
			}
			_, n := utf8.DecodeRuneInString(line)
			line = line[n:]
		}
		entries = []any{line}
	}
	if offset > 0 {
		result["offset"] = offset
	}
	page := []any{}
	used, chars := 0, 0
	for _, entry := range entries {
		remaining := pageBytes - s.bytes - used
		left := maxChars - chars
		if left == 0 {
			break
		}
		line, isText := entry.(string)
		size := remaining + 1
		length := 0
		if !isText || len(line) <= remaining {
			raw, err := ModelJSON(entry)
			if err != nil {
				return err
			}
			size = len(raw)
			if isText {
				length = utf8.RuneCountInString(line)
			} else {
				length = utf8.RuneCount(raw)
			}
		}
		if size > remaining || length > left {
			if !isText {
				if len(page) == 0 {
					result["hint"] = "select a smaller field or inspect in a fresh program"
				}
				break
			}
			part, n, cost := fittingPrefix(line, remaining, left)
			if n == 0 {
				if len(page) == 0 {
					return fmt.Errorf("inspection budget reached; continue in the next program")
				}
				break
			}
			result["next"] = start + len(page)
			result["next_offset"] = offset + n
			page = append(page, part)
			used += cost
			chars += n
			break
		}
		used += size
		chars += length
		page = append(page, entry)
	}
	if metadataOnly {
		result["page_chars"] = chars
		result["page_bytes"] = used
		result["page_items"] = len(page)
	} else {
		result["items"] = page
		s.bytes += used
	}
	if next := start + len(page); next < total && result["next"] == nil {
		result["next"] = next
	}
	s.pages = append(s.pages, result)
	return nil
}
