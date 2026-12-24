// Package builtin holds the programs that ship inside the executable.
package builtin

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	skai "skai/v4"
)

const textLimit = 4096

type object = map[string]any

func failed(reason string) any { return object{"status": "failed", "error": reason} }

func question(args json.RawMessage) (string, bool) {
	var v struct{ Text string }
	err := json.Unmarshal(args, &v)
	return v.Text, err == nil && strings.TrimSpace(v.Text) != "" && len(v.Text) <= textLimit
}

// Think stands in for a model. It is local and deterministic.
func Think(delay time.Duration) skai.Program {
	return skai.Program{
		Name: "think", Version: 1, Operations: []string{"ask"}, LeavesSkai: true,
		Run: func(_ string, args json.RawMessage, view skai.View) any {
			text, ok := question(args)
			if !ok {
				return failed(fmt.Sprintf("expected 1 to %d bytes of text", textLimit))
			}
			time.Sleep(delay)
			return object{
				"status": "ok", "revision": view.Revision, "references": append([]string{}, view.Handles...),
				"text": fmt.Sprintf("%s (revision %d, %d changes)", text, view.Revision, len(view.Values)),
			}
		},
	}
}

var valueOf = regexp.MustCompile(`^value\(\$([1-9][0-9]*)\)$`)

// Human evaluates a small read-only vocabulary against a view.
func Human() skai.Program {
	return skai.Program{
		Name: "human", Version: 1, Operations: []string{"eval"},
		Run: func(_ string, args json.RawMessage, view skai.View) any {
			text, _ := question(args)
			text = strings.TrimSpace(text)
			if text == "count()" {
				return object{"status": "ok", "revision": view.Revision, "result": len(view.Values)}
			}
			m := valueOf.FindStringSubmatch(text)
			if m == nil {
				return failed("expected count() or value($n)")
			}
			n, err := strconv.Atoi(m[1])
			if err != nil || n > len(view.Values) {
				return failed("no such change in the view")
			}
			return object{"status": "ok", "revision": view.Revision, "result": view.Values[n-1]}
		},
	}
}
