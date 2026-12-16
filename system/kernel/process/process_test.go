package process

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func resume(t *testing.T, source string, f Frame) End {
	t.Helper()
	end, err := Resume(source, ".", f, 100000)
	if err != nil {
		t.Fatal(err)
	}
	return end
}

func TestOpenRequest(t *testing.T) {
	src := `def main(v):
    fd = open(3, "pkg", ["read", "read"])
    return exec("read", fd, path="a.go")
`
	end := resume(t, src, Frame{})
	if q := end.Request; q == nil || *q != (Request{Op: "open", FD: 3, Path: "pkg", Rights: "read"}) {
		t.Fatalf("%+v", end)
	}
	f := Frame{History: logOf(Exchange{Request: *end.Request, Outcome: Outcome{Value: "4"}})}
	end = resume(t, src, f)
	if q := end.Request; q == nil || *q != (Request{Op: "read", FD: 4, Path: "a.go"}) {
		t.Fatalf("%+v", end)
	}
	f.History = f.History.Append(Exchange{Request: *end.Request, Outcome: Outcome{Value: "text"}})
	if end = resume(t, src, f); end.Result.Value != "text" {
		t.Fatalf("%+v", end)
	}
	h := f.History.All()
	h[0].Request.Path = "other"
	f.History = logOf(h...)
	if _, err := Resume(src, ".", f, 100000); err == nil {
		t.Fatal("replay accepted a different open")
	}
	if end = resume(t, "def main(v):\n    return exec(\"open\", 3)\n", Frame{}); !strings.Contains(end.Result.Error, "reserved") {
		t.Fatalf("%+v", end)
	}
}

const evaluate = `def main(program):
    fresh()
    return evaluate(program)
`

func TestEvaluatedPaths(t *testing.T) {
	derive := Frame{Grants: []string{"read"}, Input: `done(tools.read(3, "secret").stdout)`}
	end := resume(t, evaluate, derive)
	if end.Request != nil || !strings.Contains(end.Result.Value, "must derive from a handle") {
		t.Fatalf("derive-only frame used an authored path: %+v", end)
	}
	derive.Input = `open(3, "secret", ["read"])`
	if end = resume(t, evaluate, derive); end.Request != nil {
		t.Fatalf("derive-only frame opened an authored path: %+v", end)
	}
	create := Frame{Grants: []string{"read", "create"}, Input: `fd = open(3, "pkg", ["read"])
done(tools.cat(fd, "a.go").stdout)`}
	end = resume(t, evaluate, create)
	if q := end.Request; q == nil || *q != (Request{Generation: 1, Op: "open", FD: 3, Path: "pkg", Rights: "read"}) {
		t.Fatalf("%+v", end)
	}
	create.History = logOf(Exchange{Request: *end.Request, Outcome: Outcome{Value: "4"}})
	end = resume(t, evaluate, create)
	if q := end.Request; q == nil || *q != (Request{Generation: 1, Op: "cat", Level: 4, FD: 4, Path: "a.go"}) {
		t.Fatalf("%+v", end)
	}
}

func TestToolsFollowGrants(t *testing.T) {
	f := Frame{Grants: []string{"read", "create"}, Input: `done(tools.help())`}
	end := resume(t, evaluate, f)
	for _, name := range []string{"cat", "grep", "head", "pwd", "read"} {
		if !strings.Contains(end.Result.Value, name) {
			t.Errorf("missing %s in %s", name, end.Result.Value)
		}
	}
	for _, name := range []string{"ls", "write", "edit", "mkdir"} {
		if strings.Contains(end.Result.Value, name) {
			t.Errorf("bound %s without its right: %s", name, end.Result.Value)
		}
	}
	f.Input = `tools.write(3, "x", "y")`
	if end = resume(t, evaluate, f); end.Request != nil {
		t.Fatal("called an unbound tool")
	}
}

func logOf(exchanges ...Exchange) *Log[Exchange] {
	var l *Log[Exchange]
	for _, e := range exchanges {
		l = l.Append(e)
	}
	return l
}

// A delta carries new values and new names; state() lists every name again.
func TestDeltaShowsChanges(t *testing.T) {
	src := `def main(v):
    return "\n".join([remember(v, "user"), evaluate("x = 1"), remember("again", "user"), state()])
`
	end := resume(t, src, Frame{Input: "hi"})
	var d []Delta
	for _, line := range strings.Split(end.Result.Value, "\n") {
		var x Delta
		if err := json.Unmarshal([]byte(line), &x); err != nil {
			t.Fatalf("%v: %s", err, end.Result.Value)
		}
		d = append(d, x)
	}
	if len(d[0].Held) != 1 || d[0].Held[0].N != 2 || d[0].Held[0].From != "user" || d[0].Names != nil {
		t.Errorf("first delta: %+v", d[0])
	}
	if d[1].Held != nil || !slices.Equal(d[1].Names, []string{"x"}) {
		t.Errorf("evaluate delta: %+v", d[1])
	}
	if d[2].Names != nil || d[2].Held[0].N != 3 {
		t.Errorf("second message: %+v", d[2])
	}
	if d[3].Held != nil || !slices.Equal(d[3].Names, []string{"x"}) {
		t.Errorf("state: %+v", d[3])
	}
}
