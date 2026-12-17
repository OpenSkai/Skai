package studio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	protocol "skai/system/host/lease"
	"skai/system/kernel/run"
)

type paperModel struct {
	model
	inputs []string
}

func (m *paperModel) Exec(ctx context.Context, x run.Execute) (run.Observation, error) {
	m.inputs = append(m.inputs, x.Value)
	return m.model.Exec(ctx, x)
}

func TestPaperHandlesAndReplay(t *testing.T) {
	ws, base := dirs(t)
	m := &paperModel{model: model{replies: []string{
		`{"program":"r = tools.cat(3, held(2))"}`,
		`{"message":"Read $3.","placement":{"relative_to":"$2","x":320,"y":-40}}`,
		`{"program":"done(held(4))"}`,
		`{"message":"Again.","placement":{"relative_to":"$4","x":"bad","y":1}}`,
	}}}
	serve := func(in *bytes.Buffer) []map[string]any {
		t.Helper()
		b := Bridge{Base: base, Provider: m}
		var out bytes.Buffer
		if err := b.Serve(context.Background(), in, &out); !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
		return events(t, &out)
	}
	first := thinkLine(ws, "open", "report.txt")
	first["paper"] = Paper{Point: Point{10, -20}}
	turn := thinkLine(ws, "turn", "What was that?")
	turn["paper"] = Paper{Point: Point{327, -64}, Nearby: []Nearby{{4, 3, 4}, {2, 0, -10}, {3, 0, 0}}}
	inspect := map[string]any{"protocol": protocol.Version, "op": "handle", "level": 4}
	es := serve(lines(first, turn, inspect))
	if kinds(es) != "reply,reply,handle" || es[0]["userHandle"] != float64(2) || es[0]["messageHandle"] != float64(4) || es[1]["userHandle"] != float64(5) || es[1]["placement"] != nil || es[2]["text"] != "Read $3." || es[2]["origin"] != "assistant" {
		t.Fatal(es)
	}
	for _, part := range []string{"Paper for $5 at x=327 y=-64", "$4 dx=3 dy=4 distance=5.0 slope=1.33", "slope=vertical", "slope=coincident"} {
		if !strings.Contains(m.inputs[2], part) {
			t.Fatal(m.inputs)
		}
	}
	if !strings.Contains(m.inputs[3], "Read $3.") {
		t.Fatal(m.inputs)
	}
	open := thinkLine(ws, "open", "")
	open["resume"] = true
	es = serve(lines(open, inspect))
	if kinds(es) != "user,reply,user,reply,ready,handle" || es[0]["text"] != "report.txt" || es[0]["position"].(map[string]any)["y"] != float64(-20) || es[1]["placement"].(map[string]any)["x"] != float64(320) || es[5]["text"] != "Read $3." || m.calls != 4 {
		t.Fatal(es)
	}
}

func TestBatchOneTurnDistinctHandles(t *testing.T) {
	ws, base := dirs(t)
	m := &paperModel{model: model{replies: []string{`{"message":"Both."}`}}}
	serve := func(in *bytes.Buffer) []map[string]any {
		t.Helper()
		b := Bridge{Base: base, Provider: m}
		var out bytes.Buffer
		if err := b.Serve(context.Background(), in, &out); !errors.Is(err, io.EOF) {
			t.Fatal(err)
		}
		return events(t, &out)
	}
	first := thinkLine(ws, "open", "second")
	first["paper"] = Paper{Point: Point{320, 20}, Previous: []PaperNote{{Text: "first", Point: Point{0, 0}}}}
	inspect := map[string]any{"protocol": protocol.Version, "op": "handle", "level": 2}
	es := serve(lines(first, inspect))
	if kinds(es) != "reply,handle" || es[0]["userHandle"] != float64(3) || es[0]["messageHandle"] != float64(4) || es[1]["text"] != "first" {
		t.Fatal(es)
	}
	if len(m.inputs) != 1 || !strings.Contains(m.inputs[0], "Paper for $2 at x=0 y=0") || !strings.Contains(m.inputs[0], "Paper for $3 at x=320 y=20") {
		t.Fatal(m.inputs)
	}
	open := thinkLine(ws, "open", "")
	open["resume"] = true
	inspect["level"] = 3
	es = serve(lines(open, inspect))
	if kinds(es) != "user,user,reply,ready,handle" || es[0]["text"] != "first" || es[1]["position"].(map[string]any)["x"] != float64(320) || es[4]["text"] != "second" || m.calls != 1 {
		t.Fatal(es)
	}
}

func TestRecentChanges(t *testing.T) {
	paper := &Paper{Recent: []PaperChange{
		{Kind: "pin", Handle: 1},
		{Kind: "user", Handle: 19, At: &Point{5, 7}},
		{Kind: "reply", Handle: 20, Parent: 19, Attempt: &Point{-730, 1113.8}, Blocker: 16, At: &Point{-730, 2263.8}},
		{Kind: "resize", Moved: []PaperMove{{Handle: 7, From: Point{50, 100}, To: Point{50, 150}}}},
		{Kind: "pin", Handle: 7},
		{Kind: "unpin", Handle: 7},
	}}
	v := paperPacket("hello", paper).View
	if strings.Count(v, "\n- ") != 5 || strings.Contains(v, "pinned $1") || !strings.Contains(v, "Agent reply $20 to $19 rejected at (-730,1113.8) by $16, landed at (-730,2263.8)") || !strings.Contains(v, "moved $7 (50,100) to (50,150)") {
		t.Fatal(v)
	}
}
