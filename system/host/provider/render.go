package provider

import (
	"encoding/json"
	"fmt"
	"strings"

	"skai/system/kernel/process"
)

// render writes a frame's delta as the text Claude reads. Each held value
// is a <held> element whose attributes come from the runtime, so content
// can name a sender but cannot become one. Input that is not a delta, such
// as a judge's prompt, passes through. Text before the delta is the image's
// own note and is kept.
func render(input string) string {
	i := strings.IndexByte(input, '{')
	if i < 0 {
		return input
	}
	var d process.Delta
	dec := json.NewDecoder(strings.NewReader(input[i:]))
	dec.DisallowUnknownFields()
	if dec.Decode(&d) != nil || dec.More() {
		return input
	}
	var b strings.Builder
	b.WriteString(input[:i])
	for _, h := range d.Held {
		fmt.Fprintf(&b, "<held n=\"%d\" from=%s", h.N, attr(h.From))
		if h.Call != "" {
			fmt.Fprintf(&b, " call=%s", attr(h.Call))
		}
		b.WriteString(">\n" + quote(value(h.Value)) + "\n</held>\n")
	}
	var state []string
	if len(d.Names) > 0 {
		state = append(state, "new names: "+strings.Join(d.Names, ", "))
	}
	if len(state) > 0 {
		b.WriteString("<state>\n" + quote(strings.Join(state, "\n")) + "\n</state>\n")
	}
	if e := d.End; e != nil {
		if e.Error != "" {
			b.WriteString("<end error>\n" + quote(e.Error) + "\n</end>\n")
		} else {
			b.WriteString("<end>\n" + quote(e.Value) + "\n</end>\n")
		}
	}
	// A print-only program can produce {}. The CLI rejects empty stdin,
	// including on --resume. Keep the observation explicit on replay too.
	out := strings.TrimSuffix(b.String(), "\n")
	if strings.TrimSpace(out) == "" {
		return "<state>\nNo new observations. print() output is discarded. Use done(value) to inspect a value.\n</state>"
	}
	return out
}

// value shows a tool result as its output, with any error after it.
func value(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case map[string]any:
		out, _ := v["stdout"].(string)
		if e, _ := v["error"].(string); e != "" {
			out += "\nerror: " + e
		}
		return out
	}
	data, _ := json.Marshal(v)
	return string(data)
}

// quote keeps content from closing or opening an element.
func quote(s string) string {
	for _, tag := range []string{"held", "state", "end", "reply", "locations"} {
		s = strings.ReplaceAll(s, "</"+tag, "&lt;/"+tag)
		s = strings.ReplaceAll(s, "<"+tag, "&lt;"+tag)
	}
	return s
}

func attr(s string) string {
	return `"` + strings.NewReplacer(`&`, "&amp;", `"`, "&quot;", "<", "&lt;", "\n", " ").Replace(s) + `"`
}
