package studio

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"skai/system/host/provider"
	"skai/system/kernel/process"
)

// maxShown bounds the value a handle lookup sends to the desktop.
const maxShown = 1 << 20

// handle is what Think's frame knows about one held value, $n, read from
// its committed history. Origin says how the frame came to hold it.
type handle struct {
	Kind    string   `json:"kind"`
	Level   int      `json:"level"`
	Origin  string   `json:"origin,omitempty"` // intent, message, tool or program
	Text    string   `json:"text"`
	Request string   `json:"request,omitempty"`
	Program string   `json:"program,omitempty"`
	Notices []string `json:"notices,omitempty"`
	Error   string   `json:"error,omitempty"`
	State   string   `json:"state"`
}

// explain finds $n in Think's history. A tool request records the level its
// result takes. Each model request carries the delta Think sent, which holds
// every new value exactly as the model saw it, with the source the runtime
// recorded: a program the model wrote, or a message such as the person's.
func explain(f *process.Frame, n int) handle {
	h := handle{Kind: "handle", Level: n}
	if n == 1 {
		h.Origin, h.Text = "intent", f.Intent
		return h
	}
	var shown *json.RawMessage
	var from string
	var tool *process.Exchange
	program := ""
	for _, ex := range f.History.All() {
		q := ex.Request
		if q.Level == n && tool == nil {
			tool = &ex
		}
		if q.Op == "reply" {
			if reply := replyEvent(q.Value); reply.MessageHandle == n {
				h.Origin, h.Text = "assistant", reply.Text
				break
			}
		}
		if q.Op != "model" {
			continue
		}
		if shown == nil {
			var delta struct {
				Held []struct {
					N     int
					From  string
					Value json.RawMessage
				}
			}
			if i := strings.IndexByte(q.Value, '{'); i >= 0 && json.Unmarshal([]byte(q.Value[i:]), &delta) == nil {
				for _, v := range delta.Held {
					if v.N == n {
						shown, from, h.Program = &v.Value, v.From, program
					}
				}
			}
		}
		var reply struct{ Program string }
		json.Unmarshal([]byte(ex.Outcome.Value), &reply)
		program = reply.Program
	}
	switch {
	case h.Origin == "assistant":
	case tool != nil:
		h.Origin, h.Program = "tool", ""
		h.Request = call(tool.Request)
		h.Text = tool.Outcome.Value
		if tool.Outcome.Error != "" {
			h.Text += "\n" + tool.Outcome.Error
		}
	case shown == nil:
		h.Error = fmt.Sprintf("Think has not shown $%d to the model.", n)
		return h
	case from == "program":
		h.Origin = "program"
	default:
		h.Origin, h.Program = "message", ""
	}
	if shown != nil && tool == nil {
		var s string
		if json.Unmarshal(*shown, &s) == nil {
			h.Text = s
		} else {
			h.Text = string(*shown)
		}
	}
	if len(h.Text) > maxShown {
		h.Text = h.Text[:maxShown] + fmt.Sprintf("\n… %d more bytes", len(h.Text)-maxShown)
	}
	for _, msg := range f.Notices {
		if strings.HasPrefix(msg, fmt.Sprintf("$%d ", n)) {
			h.Notices = append(h.Notices, msg)
		}
	}
	return h
}

// fresh says where a read came from and, for a whole file, whether the
// workspace still matches it.
func (h *handle) fresh(f *process.Frame, root *os.Root, whole bool, value string) {
	for _, o := range f.Reads.All() {
		if o.Level != h.Level {
			continue
		}
		note := fmt.Sprintf("Read %s at transaction %d.", o.Path, o.Transaction)
		if whole {
			switch data, err := root.ReadFile(o.Path); {
			case err != nil:
				note += " It can no longer be read."
			case string(data) == value:
				note += " Unchanged since."
			default:
				note += " The file has changed since."
			}
		}
		h.Notices = append(h.Notices, note)
	}
}

// call shows a tool request in the dialect the program wrote it in.
func call(q process.Request) string {
	args := []string{fmt.Sprint(q.FD)}
	if q.Path != "" {
		args = append(args, fmt.Sprintf("%q", q.Path))
	}
	if q.Value != "" {
		args = append(args, fmt.Sprintf("<%d bytes>", len(q.Value)))
	}
	return "tools." + q.Op + "(" + strings.Join(args, ", ") + ")"
}

// window is the model's context as the Claude CLI last sent it.
type window struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	provider.Window
	Error string `json:"error,omitempty"`
	State string `json:"state"`
}
