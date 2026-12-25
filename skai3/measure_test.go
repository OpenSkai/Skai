package main

import (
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

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

func summary(d []time.Duration) object {
	slices.Sort(d)
	return object{"samples": len(d), "median ms": ms(d[len(d)/2]), "p95 ms": ms(d[len(d)*95/100])}
}

// TestMeasure prints numbers and checks nothing: ./check.sh measure
func TestMeasure(t *testing.T) {
	if os.Getenv("SKAI3_MEASURE") == "" {
		t.Skip("set SKAI3_MEASURE")
	}
	report := func(what string, o object) {
		o["what"] = what
		line, err := encode(plain(numbers(o)))
		if err != nil {
			t.Fatal(err)
		}
		fmt.Println(string(line))
		writeRun(t.Name(), "", what, nil, o)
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
	report("a sync alone, after 3500 bytes", summary(syncs))

	big := newWorld(t, "")
	big.fail, big.quiet = "nosync:", true
	big.start()
	from, drawn := big.look("human"), 0
	for _, size := range []int{10, 2000} {
		for ; drawn < size; drawn++ {
			big.act("human", from, strokeOf(60, drawn))
		}
		data := big.data()
		var acts, views []time.Duration
		var synced, saved, worst float64
		const rounds, each = 20, 10 // so the canvas has size to size+9 strokes
		for round := range rounds {
			w := newWorld(t, "")
			w.quiet = true
			w.must(os.WriteFile(w.path, data, 0o600))
			w.start()
			w.ids = 1000000 * (round + 1)
			v := w.looks(object{"session": w.session("human"), "core": "canvas", "follow": true})
			for i := range each {
				q := act("human", v, strokeOf(60, 100000+round*each+i))
				q["id"] = w.newID()
				line, err := encode(plain(numbers(q)))
				w.must(err)
				before := w.stats()
				begin := time.Now()
				w.raw(string(line))
				answer := w.line()
				acts = append(acts, time.Since(begin))
				if answer["id"] != q["id"] || answer["state"] == nil {
					t.Fatal(answer)
				}
				v = viewOf(t, w.line())
				views = append(views, time.Since(begin))
				after := w.stats()
				synced += after["syncs"].(float64) - before["syncs"].(float64)
				bytes := after["bytes"].(float64) - before["bytes"].(float64)
				saved, worst = saved+bytes, max(worst, bytes)
			}
			w.stop()
		}
		o := summary(acts)
		o["strokes"], o["syncs for each"], o["bytes for each"], o["most bytes"] = size, synced/(rounds*each), saved/(rounds*each), worst
		report("one more stroke of 60 points, to the answer, for a page that follows and keeps up", o)
		o = summary(views)
		o["strokes"] = size
		report("the same, until its view was read too", o)
	}
	big.stop()
}

// numbers gives whole numbers the type that JSON has.
func numbers(v any) any {
	switch v := v.(type) {
	case int:
		return float64(v)
	case object:
		o := object{}
		for key, item := range v {
			o[key] = numbers(item)
		}
		return o
	}
	return v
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
