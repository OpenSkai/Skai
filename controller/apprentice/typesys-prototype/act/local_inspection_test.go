package act

import (
	"strings"
	"testing"
)

func TestLocalPreviewPreservesAuthority(t *testing.T) {
	var session Session
	f := frame()
	f.Author = "think"
	f.Selection = &Selection{LocalInspection: true, OnDemand: true, Ergonomics: true}
	driver := &fake{}
	e := session.Run(f, `
if inspect(42)!=42 or inspect("a.txt")!="a.txt":fail("changed value")
inspect([1,True,None,{"ref":held(1)}])
inspect(["item"]*5000,start=4999)
`, driver, nil)
	if e.Kind != "continue" || f.Next != 2 || len(f.Authored) != 0 || len(f.Selection.pages) != 4 {
		t.Fatalf("%+v %v %v", e, e.Refusal, f.Selection.pages)
	}
	page := f.Selection.pages[3].(map[string]any)
	if page["total"] != 5000 || page["items"].([]any)[0] != "item" {
		t.Fatal(page)
	}
	for _, code := range []string{"tools.cat(inspect(42))", "done(inspect(42),received[0],received[0])"} {
		e = session.Run(f, code, driver, nil)
		if e.Refusal == nil || len(driver.steps) != 0 || f.Next != 2 {
			t.Fatal(code, e)
		}
	}
	baseline := frame()
	baseline.Author = "think"
	baseline.Selection = &Selection{LocalInspection: true, OnDemand: true, Ergonomics: true}
	new(Session).Run(baseline, `tools.cat("a.txt")`, &fake{}, nil)
	e = session.Run(f, `tools.cat(inspect("a.txt"))`, driver, nil)
	if e.Kind != "continue" || len(driver.steps) != 1 || f.Authored[2] != "think" || f.Next != baseline.Next {
		t.Fatal(e, e.Refusal, f.Authored)
	}
}

func TestStructuredContinuation(t *testing.T) {
	for _, size := range []int{9, pageBytes} {
		record := map[string]any{"x": strings.Repeat("界\n\"<&", 2000)}
		raw, _ := ModelJSON(record)
		s := &Selection{LocalInspection: true}
		offset := 0
		var joined strings.Builder
		for {
			s.begin()
			for _, meta := range []bool{true, false} {
				if err := s.page([]any{record, 42}, "local", 0, 2, offset, size, meta); err != nil {
					t.Fatal(err)
				}
			}
			m, p := s.pages[0].(map[string]any), s.pages[1].(map[string]any)
			if m["items"] != nil || m["next_offset"] != p["next_offset"] || p["format"] != "json_text" || s.bytes > pageBytes {
				t.Fatal(m)
			}
			fragment := p["items"].([]any)[0].(string)
			joined.WriteString(fragment)
			if p["next"] == 1 {
				break
			}
			if p["next"] != 0 || p["next_offset"] != offset+len([]rune(fragment)) || fragment == "" {
				t.Fatal(p)
			}
			offset = p["next_offset"].(int)
		}
		if joined.String() != string(raw) {
			t.Fatal("fragment mismatch")
		}
	}
}
