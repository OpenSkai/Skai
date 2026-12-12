package main

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestStudio(t *testing.T) {
	for _, mode := range []string{"think", "act"} {
		input := `{"mode":"` + mode + `","node":{"goal":"list","directory":".","executables":["ls"]},"text":"tools.ls()"}
{"text":"again"}`
		calls := 0
		var out strings.Builder
		err := serve(context.Background(), strings.NewReader(input), &out, func(system, delta string) (string, error) {
			calls++
			switch calls {
			case 1:
				return `{"program":"tools.ls()"}`, nil
			case 2:
				if !strings.Contains(delta, "main.go") {
					t.Fatal(delta)
				}
			case 3:
				if !strings.Contains(delta, "again") {
					t.Fatal(delta)
				}
			}
			return `{"message":"ok"}`, nil
		})
		if mode == "act" && (err != nil || calls != 0) {
			t.Fatal(err, calls)
		}
		if mode == "think" && calls != 3 {
			t.Fatal(err, calls)
		}
		var e event
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if json.Unmarshal([]byte(lines[0]), &e) != nil || e.Kind != "exec" || !strings.Contains(e.Output, "main.go") {
			t.Fatal(lines)
		}
		if mode == "act" && !strings.Contains(lines[1], `"end"`) {
			t.Fatal(lines)
		}
	}
}

func TestNotifyTrace(t *testing.T) {
	input := `{"mode":"think","node":{"goal":"inspect","directory":".","executables":["ls"]},"text":"list"}
{"text":"reuse"}`
	var out strings.Builder
	calls := 0
	serve(context.Background(), strings.NewReader(input), &out, func(system, delta string) (string, error) {
		calls++
		if strings.Contains(delta, "human only") || strings.Contains(delta, "\"seq\"") {
			t.Fatal(delta)
		}
		switch calls {
		case 1:
			return `{"program":"files=tools.ls()\nnotify(\"reading\",\"human only\",files)"}`, nil
		case 2:
			return `{"program":"for i in range(22):\n    notify(\"note\",\"human only\",files)"}`, nil
		case 3:
			return `{"message":"listed"}`, nil
		case 4:
			return `{"program":"notify(\"note\",\"human only\",files)"}`, nil
		default:
			return `{"message":"done"}`, nil
		}
	})
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 24 || !strings.Contains(lines[21], `"dropped":3`) {
		t.Fatal(lines)
	}
	for i := 1; i <= 22; i++ {
		if i == 21 {
			continue
		}
		var e statusEvent
		if err := json.Unmarshal([]byte(lines[i]), &e); err != nil || e.Type != "status" || e.Ref != "$4" || e.TS == "" || e.Seq != 1+(i-1)%21 || e.Turn != 1+(i-1)/21 {
			t.Fatal(lines[i])
		}
	}
}
