package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
)

func engineCheck(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func studioTest(t *testing.T, path string) (*Engine, string, object) {
	t.Helper()
	e, err := NewEngine(path, "local")
	engineCheck(t, err)
	session, start, err := e.Launch("/studio")
	engineCheck(t, err)
	if _, _, err := e.Prepare(session); err == nil {
		t.Fatal("prepared before launch")
	}
	engineCheck(t, e.Outcome(start, 42, ""))
	d, view, err := e.Prepare(session)
	engineCheck(t, err)
	if d != 1 {
		t.Fatal(d)
	}
	return e, session, studioObject(t, view)
}
func studioObject(t *testing.T, data []byte) object {
	v, err := decode(data)
	engineCheck(t, err)
	return v.(object)
}
func testStroke(t *testing.T, view object, id string, x any) []byte {
	req := sceneRequest(view, id, object{"points": list{list{x, num(1)}, list{num(2), num(3)}}, "size": num(1), "color": "#000000"})
	b, err := encode(req)
	engineCheck(t, err)
	return b
}
func TestV2Full(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	e, s, v := studioTest(t, path)
	if _, err := NewEngine(path, "local"); err == nil {
		t.Fatal("lock")
	}
	if e.Installed(s, 2) == nil {
		t.Fatal("guessed receipt")
	}
	syncs := e.s.file.syncs
	a, d, w, i, err := e.Act(s, testStroke(t, v, "null", nil), 1)
	engineCheck(t, err)
	if d != 2 || i != 1 || studioObject(t, w)["state"] != v["state"] || studioObject(t, a)["done"].(object)["refused"] == nil {
		t.Fatal(string(a), string(w))
	}
	engineCheck(t, e.Installed(s, 2))
	a, d, w, i, err = e.Act(s, testStroke(t, v, "draw", num(0)), 0)
	engineCheck(t, err)
	if d != 3 || i != 1 || studioObject(t, w)["state"] == v["state"] || studioObject(t, a)["state"] != studioObject(t, w)["state"] || e.s.file.syncs != syncs+2 {
		t.Fatal(string(a), string(w))
	}
	a, d, w, i, err = e.Act(s, testStroke(t, v, "held", num(1)), 3)
	engineCheck(t, err)
	if d != 0 || i != 1 || w != nil || studioObject(t, a)["state"] == nil {
		t.Fatal(string(a))
	}
	engineCheck(t, e.Installed(s, 3))
	d, w, err = e.Prepare(s)
	engineCheck(t, err)
	if d != 4 || len(studioObject(t, w)["history"].(list)) != 2 || e.s.file.syncs != syncs+4 {
		t.Fatal(string(w))
	}
	engineCheck(t, e.Observe(s, "disconnect", "EOF"))
	n, err := e.Signal(s, "TERM")
	engineCheck(t, err)
	engineCheck(t, e.Outcome(n, 0, ""))
	if _, _, err := e.Launch("/again"); err == nil {
		t.Fatal("signal confused with exit")
	}
	engineCheck(t, e.Observe(s, "exit", "pid=42 exit status 1"))
	engineCheck(t, e.Close())
	data, err := os.ReadFile(path)
	engineCheck(t, err)
	engineCheck(t, os.WriteFile(path, append(data, []byte("torn")...), 0600))
	e, s2, v2 := studioTest(t, path)
	if s2 == s || v2["drawing"] != v["drawing"] || v2["state"] != studioObject(t, w)["state"] || len(v2["places"].(list)) != 2 {
		t.Fatal(v2)
	}
	if e.Installed(s, 4) == nil {
		t.Fatal("old session")
	}
	engineCheck(t, e.Close())
	var out bytes.Buffer
	good, err := verify(path, &Programs{}, &out)
	if !good || err != nil {
		t.Fatal(err, out.String())
	}
	engineCheck(t, index(path, io.Discard))
	if _, _, err := openLog(path, &Steps{}); err == nil {
		t.Fatal("v1 writer opened v2")
	}
}

func TestV2LifecycleEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	e, s, _ := studioTest(t, path)
	if e.Observe(s, "stall", "delivery 2") == nil {
		t.Fatal("accepted stall for unknown delivery")
	}
	engineCheck(t, e.Observe(s, "stall", "delivery 1"))
	engineCheck(t, e.Installed(s, 1))
	if e.Observe(s, "stall", "delivery 1") == nil {
		t.Fatal("accepted stall after installation")
	}
	engineCheck(t, e.Observe(s, "recovery", "delivery acknowledged"))
	for _, detail := range []string{
		"pid=999 exit status 1", "pid=420 exit status 1", "pid=42", "pid=42 exit status 256",
		"pid=42 exit status 0 pid=999", "pid=42 signal: ",
	} {
		if e.Observe(s, "exit", detail) == nil {
			t.Fatalf("accepted %q", detail)
		}
	}
	engineCheck(t, e.Observe(s, "exit", "pid=42 signal: killed"))
	engineCheck(t, e.Close())
	if ok, err := verify(path, &Programs{}, io.Discard); !ok || err != nil {
		t.Fatal("valid exit rejected", err)
	}
	data, err := os.ReadFile(path)
	engineCheck(t, err)
	at := beforeWorkerExit(t, data)
	data = data[:at]
	at = bytes.LastIndexByte(data[:len(data)-1], '\n') + 1
	last, err := readEntry(data[at:])
	engineCheck(t, err)
	last.Records[0]["detail"] = "pid=999 signal: killed"
	engineCheck(t, os.WriteFile(path, append(data[:at], last.line()...), 0600))
	if ok, _ := verify(path, &Programs{}, io.Discard); ok {
		t.Fatal("verified exit of unrelated process")
	}
	if _, err := NewEngine(path, "local"); err == nil {
		t.Fatal("opened drawing with forged exit")
	}
}

func TestV2Forgery(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	e, s, v := studioTest(t, path)
	_, _, _, _, err := e.Act(s, testStroke(t, v, "draw", num(0)), 1)
	engineCheck(t, err)
	engineCheck(t, e.Close())
	data, err := os.ReadFile(path)
	engineCheck(t, err)
	data = data[:beforeWorkerExit(t, data)]
	for name, change := range map[string]func(*Entry){
		"delivery":  func(e *Entry) { e.Crossings[0].Delivery++ },
		"receiving": func(e *Entry) { e.Crossings[0].Receiving = "wrong" },
		"target":    func(e *Entry) { e.Records[0]["target"] = v["state"] },
		"base":      func(e *Entry) { e.Records[0]["base"] = v["state"] },
		"actor":     func(e *Entry) { e.Records[0]["actor"] = "wrong" },
	} {
		t.Run(name, func(t *testing.T) {
			at := bytes.LastIndexByte(data[:len(data)-1], '\n') + 1
			last, err := readEntry(data[at:])
			engineCheck(t, err)
			change(last)
			forged := append(bytes.Clone(data[:at]), last.line()...)
			engineCheck(t, os.WriteFile(path, forged, 0600))
			if ok, _ := verify(path, &Programs{}, io.Discard); ok {
				t.Fatal("verified")
			}
			if _, err := NewEngine(path, "local"); err == nil {
				t.Fatal("opened")
			}
		})
	}
}

type v2FailSync struct{ disk }

func (v2FailSync) Sync() error { return errors.New("test sync failure") }
func TestV2FailedSync(t *testing.T) {
	path := filepath.Join(t.TempDir(), "drawing")
	e, s, v := studioTest(t, path)
	e.s.file.disk = v2FailSync{e.s.file.disk}
	a, d, w, i, err := e.Act(s, testStroke(t, v, "draw", num(0)), 1)
	if err == nil || a != nil || d != 0 || w != nil || i != 0 {
		t.Fatal("published")
	}
	size := e.s.file.size
	if e.Observe(s, "exit", "unexpected") == nil || e.Close() == nil || e.s.file.size != size {
		t.Fatal("appended after failure")
	}
}

func TestV2InvalidAct(t *testing.T) {
	e, s, v := studioTest(t, filepath.Join(t.TempDir(), "drawing"))
	data := testStroke(t, v, "stroke", num(0))
	syncs := e.s.file.syncs
	for _, bad := range [][]byte{
		bytes.Replace(data, []byte(`"by":"local"`), []byte(`"by":"other"`), 1),
		bytes.Replace(data, []byte(`"delivery":1`), []byte(`"delivery":9`), 1),
		bytes.Replace(data, []byte(`"size":1`), []byte(`"size":2,"size":1`), 1),
		bytes.Replace(data, []byte(`"size":1`), []byte(`"size":9007199254740993`), 1),
	} {
		a, d, w, i, err := e.Act(s, bad, 1)
		engineCheck(t, err)
		if studioObject(t, a)["error"] == nil || d != 0 || w != nil || i != 0 || e.s.file.syncs != syncs {
			t.Fatal(string(a))
		}
	}
	engineCheck(t, e.Close())
}

// Closing the worker appends a final wait observation after the test target.
func beforeWorkerExit(t *testing.T, data []byte) int {
	t.Helper()
	at := bytes.LastIndexByte(data[:len(data)-1], '\n') + 1
	e, err := readEntry(data[at:])
	engineCheck(t, err)
	if len(e.Records) != 1 || e.Records[0]["kind"] != "worker exit" {
		t.Fatal("missing worker exit")
	}
	return at
}
