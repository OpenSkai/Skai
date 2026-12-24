package probes

import (
	"encoding/json"
	"first"
	"first/canvas"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
)

// Run explicitly. Use a separate SKAI_LOGS directory for the large journal.
func TestCost(t *testing.T) {
	if os.Getenv("SKAI_COST") == "" {
		t.Skip("set SKAI_COST=1")
	}
	path := journal(t)
	cfg := canvas.Config()
	syncs := 0
	cfg.Hook = func(stage string) {
		if stage == "after-sync" {
			syncs++
		}
	}
	s := open(t, path, cfg)
	m := canvas.Mark{Color: "#2159b3", Size: 4.125}
	for i := 0; i < 32; i++ {
		m.Points = append(m.Points, []float64{float64(i) / 3, float64(i) / 7})
	}
	body := first.New(m)
	var costs []time.Duration
	for i := 1; i <= 2000; i++ {
		id := fmt.Sprintf("%08d", i)
		q := first.Request{Actor: "studio", ID: id, Frame: s.At(), Core: "mark/1", Keys: []string{id}, Body: body}
		start := time.Now()
		submit(t, s, q, "ok")
		costs = append(costs, time.Since(start))
		if i != 10 && i != 100 && i != 1000 && i != 2000 {
			continue
		}
		window := costs[max(0, i-100):]
		slices.Sort(window)
		stat, err := os.Stat(path)
		if err != nil || syncs != i {
			t.Fatalf("stat %v syncs %d", err, syncs)
		}
		s.Close()
		start = time.Now()
		s = open(t, path, cfg)
		recoverTime := time.Since(start)
		start = time.Now()
		data, err := json.Marshal(canvas.Project(s.Snapshot(i)))
		if err != nil || s.At() != i {
			t.Fatal(i, err)
		}
		t.Logf("marks=%d syncs=%d bytes=%d save p50=%s p95=%s reopen=%s projection=%s wireMarks=%d", i, syncs, stat.Size(), window[len(window)/2], window[len(window)*95/100], recoverTime, time.Since(start), len(data))
	}
}
