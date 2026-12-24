// What Starlark itself does at the edges the spec leans on. Appends to runs.jsonl.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"

	starjson "go.starlark.net/lib/json"
	"go.starlark.net/starlark"
	"go.starlark.net/syntax"
)

func run(src string, max uint64) (string, uint64, time.Duration) {
	th := &starlark.Thread{}
	th.SetMaxExecutionSteps(max)
	t := time.Now()
	g, err := starlark.ExecFileOptions(&syntax.FileOptions{}, th, "c.star", src, starlark.StringDict{"json": starjson.Module})
	var v starlark.Value
	if err == nil {
		v, err = starlark.Call(th, g["run"], nil, nil)
	}
	d := time.Since(t)
	if err != nil {
		return "error: " + err.Error(), th.ExecutionSteps(), d
	}
	s := v.String()
	if len(s) > 120 {
		s = s[:120] + "…"
	}
	return s, th.ExecutionSteps(), d
}

func main() {
	f, err := os.OpenFile(os.Args[1], os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		panic(err)
	}
	emit := func(c, src string, max uint64, spec string) {
		s, n, d := run(src, max)
		b, _ := json.Marshal(map[string]any{"case": c, "function": "starlark", "input": src, "output": map[string]any{"result": s, "steps": n, "ms": d.Milliseconds()}, "spec": spec})
		fmt.Fprintln(f, string(b))
		fmt.Printf("%-18s steps=%d ms=%d %.110s\n", c, n, d.Milliseconds(), s)
	}
	limit := "at most 10,000,000 Starlark steps"
	const M = 10_000_000
	emit("spin", "def run():\n  for i in range(1000000000):\n    pass\n", M, limit)
	emit("spin-costly", "def run():\n  x = list(range(3000))\n  for i in range(1000000000):\n    sorted(x)\n", 60_000, limit+" (run with 60,000)")
	emit("bignum", "def run():\n  x = 3\n  for i in range(24):\n    x = x * x\n  return x % 1000\n", M, limit)
	emit("memory", "def run():\n  s = 'a' * (1 << 28)\n  return len(s)\n", M, limit)
	emit("numbers", "def run():\n  return [json.encode(x) for x in [1.0, 1e21, -0.0, 9007199254740993, 1 << 70, 0.1]]\n", M, "Numbers are finite binary64 / Numbers that are whole arrive as integers")
	emit("decode", "def run():\n  return [json.decode(x) for x in ['1.0', '-0.0', '1e21', '9007199254740993', '10000000000000000000000']]\n", M, "Numbers that are whole arrive as integers")
	emit("eq", "def run():\n  return [1 == 1.0, True == 1, 9007199254740993 == 9007199254740992.0, 0.0 == -0.0, (1,) == [1]]\n", M, "Numbers that are whole arrive as integers")
	emit("lone", "def run():\n  return json.decode('\"\\\\ud800\"')\n", M, "strings written as ECMAScript's JSON.stringify does")
	emit("print", "print('hi')\ndef run():\n  return len('😀')\n", M, "It has no load, no clock, no files, no chance")
}
