package provider

import (
	"encoding/json"
	"strings"

	"skai/system/kernel/run"
)

// An append-only CLI session would retain every previous set of offsets.
// Rebuild the model view from the journal, using one stable block per delta
// and reply. Only the final block contains the current paper observation.
type paperBlock struct {
	Type  string            `json:"type"`
	Text  string            `json:"text"`
	Cache map[string]string `json:"cache_control,omitempty"`
}

func paperBlocks(x run.Execute) []paperBlock {
	// Keep 16–20 exchanges, evicting four at a time so the prefix usually
	// grows in place. The evaluator still holds older values by number.
	log := x.Conversation.Context
	start := max(0, (log.Len()-16)/4*4)
	var blocks []paperBlock
	var locations string
	add := func(text string) { blocks = append(blocks, paperBlock{Type: "text", Text: text}) }
	delta := func(raw string) {
		// Pencils emits numeric views before the JSON delta. Never scan a
		// held string for these markers. Preserve any earlier kernel notices.
		if i := strings.IndexByte(raw, '{'); i >= 0 {
			prefix := raw[:i]
			if j := strings.Index(prefix, "Paper for $"); j >= 0 && (j == 0 || prefix[j-1] == '\n') {
				locations = strings.TrimSpace(prefix[j:])
				raw = prefix[:j] + raw[i:]
			} else {
				var d struct{ Held []struct{ From string } }
				if json.Unmarshal([]byte(raw[i:]), &d) == nil && len(d.Held) > 0 && d.Held[0].From == "user" {
					locations = ""
				}
			}
		}
		add(render(raw))
	}
	for _, ex := range log.Since(start) {
		delta(ex.Delta)
		add("<reply>\n" + quote(ex.Reply) + "\n</reply>")
	}
	delta(x.Value)
	if locations != "" {
		blocks[len(blocks)-1].Cache = map[string]string{"type": "ephemeral", "ttl": "1h"}
		add("<locations>\n" + quote(locations) + "\n</locations>")
	}
	return blocks
}

func paperInput(x run.Execute) string {
	data, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": paperBlocks(x)}})
	return string(data) + "\n"
}
