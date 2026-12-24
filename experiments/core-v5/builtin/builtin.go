// Package builtin holds the programs that ship inside the executable.
package builtin

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	skai "skai/v5"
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
		Run: func(_ string, args json.RawMessage, view []skai.View) any {
			text, ok := question(args)
			if !ok {
				return failed(fmt.Sprintf("expected 1 to %d bytes of text", textLimit))
			}
			time.Sleep(delay)
			revisions, references := map[string]int{}, []string{}
			for _, v := range view {
				revisions[v.Name] = v.Revision
				for _, c := range v.Changes {
					references = append(references, c.Handle)
				}
			}
			return object{
				"status": "ok", "revisions": revisions, "references": references,
				"text": fmt.Sprintf("%s (seen %d changes)", text, len(references)),
			}
		},
	}
}

var valueOf = regexp.MustCompile(`^value\(\$([1-9][0-9]*)\)$`)

// Human evaluates a small read-only vocabulary against a view. Over several
// instances, revision is the total, which for one instance is its revision.
func Human() skai.Program {
	return skai.Program{
		Name: "human", Version: 1, Operations: []string{"eval"},
		Run: func(_ string, args json.RawMessage, view []skai.View) any {
			var values []json.RawMessage
			for _, v := range view {
				for _, c := range v.Changes {
					values = append(values, c.Value)
				}
			}
			text, _ := question(args)
			text = strings.TrimSpace(text)
			if text == "count()" {
				return object{"status": "ok", "revision": len(values), "result": len(values)}
			}
			m := valueOf.FindStringSubmatch(text)
			if m == nil {
				return failed("expected count() or value($n)")
			}
			n, err := strconv.Atoi(m[1])
			if err != nil || n > len(values) {
				return failed("no such change in the view")
			}
			return object{"status": "ok", "revision": len(values), "result": values[n-1]}
		},
	}
}
