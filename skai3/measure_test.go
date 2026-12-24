package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func strokeOf(points, seed int) object {
	p := []float64{}
	for i := range points {
		p = append(p, 100+float64(i)*1.25+float64(seed)/1024, 200.5+float64((i*seed)%97)/4)
	}
	return stroke(p...)
}

func middle(d []time.Duration) string {
	slices.Sort(d)
	return fmt.Sprintf("median %.2f ms, p99 %.2f ms", ms(d[len(d)/2]), ms(d[len(d)*99/100]))
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// TestMeasure prints numbers and checks nothing. SKAI3_MEASURE=1 go test -run TestMeasure -v .
func TestMeasure(t *testing.T) {
	if os.Getenv("SKAI3_MEASURE") == "" {
		t.Skip("set SKAI3_MEASURE")
	}
	f, err := os.Create(filepath.Join(t.TempDir(), "sync"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var syncs []time.Duration
	for range 200 {
		f.Write(make([]byte, 3500))
		begin := time.Now()
		if err := f.Sync(); err != nil {
			t.Fatal(err)
		}
		syncs = append(syncs, time.Since(begin))
	}
	t.Logf("a sync alone, after 3500 bytes: %s", middle(syncs))

	big := newWorld(t, "")
	big.fail = "nosync:"
	big.start()
	frame := big.look("human").State
	drawn := 0
	for _, size := range []int{10, 500, 2000, 5000} {
		for ; drawn < size; drawn++ {
			frame = big.act("human", frame, strokeOf(60, drawn)).Frame
		}
		big.stop()
		w := newWorld(t, "")
		w.must(os.WriteFile(w.path, big.data(), 0o600))
		big.start()

		var opens, looks []time.Duration
		for range 5 {
			begin := time.Now()
			w.start()
			w.stats()
			opens = append(opens, time.Since(begin))
			w.stop()
		}
		w.start()
		w.ids = 1000000 // the first are in the log
		w.stats()       // once it has opened
		answer := 0
		for range 5 {
			w.ask(object{"op": "look", "by": "human", "core": "canvas"})
			begin := time.Now()
			line, _ := w.out.ReadBytes('\n')
			looks = append(looks, time.Since(begin))
			answer = len(line)
		}
		v := w.look("human")
		for _, points := range []int{60, 500} {
			before := w.stats()
			var acts []time.Duration
			const n = 200
			f := v.State
			for i := range n {
				q := act("human", "canvas", f, strokeOf(points, 100000*points+i))
				q["id"] = w.newID()
				line, _ := encode(plain(q))
				begin := time.Now()
				w.raw(string(line))
				answer, _ := w.out.ReadBytes('\n')
				acts = append(acts, time.Since(begin))
				if !bytes.Contains(answer, []byte("landed")) {
					t.Fatalf("%s", answer)
				}
			}
			after := w.stats()
			per := func(key string) float64 { return (after[key].(float64) - before[key].(float64)) / n }
			t.Logf("%5d strokes, one more of %3d points: %s, %.0f syncs, %.0f bytes", size, points, middle(acts), per("syncs"), per("bytes"))
		}
		t.Logf("%5d strokes: open %s; look %s, %.1f MB answered; log %.1f MB", size, middle(opens), middle(looks),
			float64(answer)/1e6, float64(len(big.data()))/1e6)
		w.stop()
		begin := time.Now()
		w.verifies()
		t.Logf("%5d strokes and 400 more: verify %.0f ms", size, ms(time.Since(begin)))
	}
	big.stop()

	// How long a mark can be before the core has used its steps.
	w := newWorld(t, "")
	w.start()
	low, high := 2, 200000
	for high-low > 100 {
		mid := (low + high) / 2
		if r := w.act("human", w.look("human").State, strokeOf(mid, 1)); r.Failed == "" {
			low = mid
		} else {
			high = mid
		}
	}
	t.Logf("the longest mark that fits in %d steps has about %d points", maxSteps, low)
	w.stop()
}

// plain gives lists of texts the type that JSON has.
func plain(v any) any {
	switch v := v.(type) {
	case object:
		o := object{}
		for key, item := range v {
			o[key] = plain(item)
		}
		return o
	case []string:
		return texts(v)
	}
	return v
}
