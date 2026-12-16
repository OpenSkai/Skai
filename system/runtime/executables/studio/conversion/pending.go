// Code ported from the prototype conversion chain. See service.go.
package conversion

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"skyra/system/image/studio/act"
)

func (e *Service) pending(req act.Exec) act.Observation {
	a := req.Argv
	if len(a) != 3 || req.FlagCount != 0 || e.Pending == nil || !slices.Contains(e.Node.Executables, "ls") || !slices.Contains(e.Node.Executables, "cat") || e.Human.Check([]string{"ls", "cat"}) != nil {
		return act.Observation{Exit: 1, Stderr: "pending takes no arguments and requires tree read grants"}
	}
	open, held, err := e.Pending()
	if err != nil {
		return act.Observation{Exit: 1, Stderr: err.Error()}
	}
	refs := map[string]int{}
	for n, v := range held {
		m, _ := v.(map[string]any)
		argv, _ := m["argv"].([]any)
		if len(argv) == 2 && argv[0] == "conversion" && argv[1] == "propose" {
			if id, ok := m["id"].(string); ok {
				refs[id] = n
			}
		}
	}
	ids := make([]string, 0, len(open))
	for id := range open {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		if refs[a] == refs[b] {
			return strings.Compare(a, b)
		}
		return refs[b] - refs[a]
	})
	rows := []map[string]any{}
	for _, id := range ids {
		p := open[id]
		kind, status, ref := "intent", "pending", ""
		if p.Batch != "" {
			kind = "implementation"
		}
		if refs[id] != 0 {
			ref = fmt.Sprintf("$%d", refs[id])
		}
		names := []string{}
		for _, c := range p.Changes {
			names = append(names, c.Name)
			if c.Source != nil && !c.Source.Ready() {
				status = "blocked"
			}
		}
		rows = append(rows, map[string]any{"id": id, "ref": ref, "kind": kind, "message": p.Message, "names": names, "status": status})
	}
	data, _ := json.Marshal(map[string]any{"proposals": rows, "count": len(rows)})
	return act.Observation{Stdout: string(data)}
}
