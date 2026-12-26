package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
	"unicode/utf8"

	"go.starlark.net/starlark"
)

const budget = 2 * time.Second

// The other process, as the supervisor sees it.
type Worker struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

func (w *Worker) kill() int {
	if w.cmd == nil {
		return 0
	}
	w.cmd.Process.Kill()
	w.cmd.Wait()
	c := w.cmd.ProcessState.ExitCode()
	w.cmd = nil
	return c
}
func (s *Sup) runCore(a *Act, src, x *H) ([]*H, string) {
	stop := func(k string) ([]*H, string) {
		s.w.kill()
		if FAULT == "failed-not-stopped" {
			return []*H{mk(M{"failed": k})}, k
		}
		return []*H{mk(M{"failed": "the worker was stopped", "stopped": k})}, k
	}
	parts := L{}
	for _, p := range x.P {
		h := s.handles[p]
		if h == nil {
			h = nothing
			if p != nothing.name() {
				h = mk(M{"state": a.core})
			}
		}
		m := h.json()
		m["handle"] = p
		parts = append(parts, m)
	}
	if s.w.cmd == nil {
		self, _ := os.Executable()
		s.w.cmd = exec.Command(self, "worker", FAULT)
		s.w.cmd.Env = []string{}
		s.w.in, _ = s.w.cmd.StdinPipe()
		o, _ := s.w.cmd.StdoutPipe()
		s.w.out = bufio.NewReaderSize(o, 1<<16)
		if e := s.w.cmd.Start(); e != nil {
			fatal(e)
		}
	}
	type got struct {
		line string
		long bool
		err  error
	}
	c, w := make(chan got, 1), *s.w
	t0 := time.Now()
	go func() {
		io.WriteString(w.in, canon(M{"source": src.V.(M)["source"], "input": M{"value": "step", "parts": parts}})+"\n")
		var b []byte
		for {
			p, e := w.out.ReadSlice('\n')
			b = append(b, p...)
			if len(b) > maxLine+1 {
				c <- got{long: true}
				return
			}
			if e != bufio.ErrBufferFull {
				c <- got{string(b), false, e}
				return
			}
		}
	}()
	left := budget - a.used
	if FAULT == "no-budget" {
		left = 5 * budget
	}
	var g got
	select {
	case g = <-c:
	case <-time.After(left):
		return stop("time")
	}
	a.used += time.Since(t0)
	if g.long {
		return stop("size")
	}
	if g.err != nil {
		w.cmd.Wait()
		k := "exit"
		if w.cmd.ProcessState.ExitCode() == 77 {
			k = "memory"
		}
		s.w.cmd = nil
		s.w.cmd = nil
		return []*H{mk(M{"failed": "the worker was stopped", "stopped": k})}, k
	}
	v, err := parse(g.line)
	if err != nil {
		return stop("exit")
	}
	hs := []*H{}
	for _, x := range v.(L) {
		h := mk(x.(M)["value"])
		for _, p := range x.(M)["parts"].(L) {
			h.P = append(h.P, str(p))
		}
		hs = append(hs, h)
	}
	return hs, ""
}

// The other process itself.
func work() {
	lines := make(chan string)
	go func() {
		r := bufio.NewReaderSize(os.Stdin, 1<<20)
		for {
			l, e := r.ReadString('\n')
			if e != nil {
				os.Exit(0)
			}
			lines <- l
		}
	}()
	go func() {
		var m runtime.MemStats
		for {
			time.Sleep(5 * time.Millisecond)
			if runtime.ReadMemStats(&m); m.HeapAlloc > 256<<20 && FAULT != "no-budget" {
				os.Exit(77)
			}
		}
	}()
	compiled := map[string]starlark.StringDict{}
	out := bufio.NewWriterSize(os.Stdout, 1<<16)
	for l := range lines {
		v, e := parse(l)
		if e != nil {
			os.Exit(3)
		}
		src := v.(M)["source"].(string)
		r := L{}
		for _, h := range runStar(compiled, src, v.(M)["input"].(M)) {
			r = append(r, h.json())
		}
		out.WriteString(canon(r) + "\n")
		out.Flush()
	}
}

func toStar(v any) starlark.Value {
	switch v := v.(type) {
	case nil:
		return starlark.None
	case bool:
		return starlark.Bool(v)
	case int:
		return starlark.MakeInt(v)
	case float64:
		if v == math.Trunc(v) {
			i, _ := new(big.Float).SetFloat64(v).Int(nil)
			return starlark.MakeBigInt(i)
		}
		return starlark.Float(v)
	case string:
		return starlark.String(v)
	case L:
		l := []starlark.Value{}
		for _, x := range v {
			l = append(l, toStar(x))
		}
		return starlark.NewList(l)
	case M:
		d := starlark.NewDict(len(v))
		for _, k := range keysOf(v) {
			d.SetKey(starlark.String(k), toStar(v[k]))
		}
		return d
	}
	panic("toStar")
}
func fromStar(v starlark.Value, deep int) (any, error) {
	bad := errors.New("not JSON: " + v.Type())
	if deep > 1010 {
		return nil, bad
	}
	switch v := v.(type) {
	case starlark.NoneType:
		return nil, nil
	case starlark.Bool:
		return bool(v), nil
	case starlark.Int:
		f, _ := new(big.Float).SetInt(v.BigInt()).Float64()
		if math.IsInf(f, 0) {
			return nil, bad
		}
		if i, _ := new(big.Float).SetFloat64(f).Int(nil); i.Cmp(v.BigInt()) != 0 && FAULT != "rounds" {
			return nil, bad
		}
		return f, nil
	case starlark.Float:
		if math.IsInf(float64(v), 0) || math.IsNaN(float64(v)) {
			return nil, bad
		}
		return float64(v), nil
	case starlark.String:
		if !utf8.ValidString(string(v)) {
			return nil, bad
		}
		return string(v), nil
	case *starlark.Dict:
		m := M{}
		for _, kv := range v.Items() {
			k, ok := kv[0].(starlark.String)
			if !ok || !utf8.ValidString(string(k)) {
				return nil, bad
			}
			x, e := fromStar(kv[1], deep+1)
			if e != nil {
				return nil, e
			}
			m[string(k)] = x
		}
		return m, nil
	case starlark.Indexable: // list, tuple
		if _, ok := v.(starlark.Iterable); !ok {
			return nil, bad
		}
		l := L{}
		for i := 0; i < v.Len(); i++ {
			x, e := fromStar(v.Index(i), deep+1)
			if e != nil {
				return nil, e
			}
			l = append(l, x)
		}
		return l, nil
	}
	return nil, bad
}
func failed(why string, ret starlark.Value) []*H {
	m := M{"failed": why}
	if ret != nil {
		if j, e := fromStar(ret, 0); e == nil && deep(j) < 990 {
			m["returned"] = j
		} else {
			m["returned"] = strings.ToValidUTF8(ret.String(), "?")
		}
	}
	return []*H{mk(m)}
}

// Runs a core. The last handle is its output, those before it are new parts.
func runStar(compiled map[string]starlark.StringDict, source string, in M) []*H {
	known := map[string]bool{}
	for _, p := range in["parts"].(L) {
		known[str(p.(M)["handle"])] = true
		for _, q := range p.(M)["parts"].(L) {
			known[str(q)] = true
		}
	}
	th := &starlark.Thread{Print: func(*starlark.Thread, string) {}}
	th.SetMaxExecutionSteps(1000000)
	g := compiled[source]
	if g == nil {
		var err error
		if g, err = starlark.ExecFile(th, "core.star", source, nil); err != nil {
			return failed(err.Error(), nil)
		}
		g.Freeze()
		compiled[source] = g
	}
	fn, ok := g["run"].(starlark.Callable)
	if !ok {
		return failed("no run", nil)
	}
	ret, err := starlark.Call(th, fn, starlark.Tuple{toStar(in)}, nil)
	if err != nil {
		return failed(err.Error(), nil)
	}
	j, err := fromStar(ret, 0)
	if err != nil {
		return failed(err.Error(), ret)
	}
	hs := []*H{}
	var build func(v any, top bool) (string, error)
	build = func(v any, top bool) (string, error) {
		if n, ok := v.(string); ok && !top {
			if !known[n] {
				return "", errors.New("a part that was not in its input: " + n)
			}
			return n, nil
		}
		m, ok := v.(M)
		if !ok || len(m) != 2 {
			return "", errors.New("not a handle")
		}
		val, a := m["value"]
		ps, b := m["parts"].(L)
		if !a || !b || deep(val) > 1000 {
			return "", errors.New("not a handle")
		}
		h := mk(val)
		for _, p := range ps {
			n, e := build(p, false)
			if e != nil {
				return "", e
			}
			h.P = append(h.P, n)
		}
		hs = append(hs, h)
		return h.name(), nil
	}
	if _, e := build(j, true); e != nil {
		return failed(e.Error(), ret)
	}
	out := hs[len(hs)-1]
	m, ok := out.V.(M)
	if !ok {
		return failed("not a form", ret)
	}
	if a, has := m["ask"]; has {
		if _, str := a.(string); !str || len(m) != 1 || len(out.P) != 2 {
			return failed("not an ask", ret)
		}
		return hs
	}
	_, d := m["done"]
	put, p := m["put"]
	if !d || (p && len(m) != 2) || (!p && len(m) != 1) {
		return failed("not a form", ret)
	}
	if p {
		pm, ok := put.(M)
		if !ok {
			return failed("put is not places", ret)
		}
		index := func(v any) bool {
			f, ok := v.(float64)
			return v == nil || ok && f == math.Trunc(f) && f >= 0 && int(f) < len(out.P)
		}
		for _, v := range pm {
			if l, ok := v.(L); ok {
				if len(l) == 2 && index(l[0]) {
					if f, ok := l[1].(float64); ok && f == math.Trunc(f) {
						continue
					}
				}
			} else if index(v) {
				continue
			}
			return failed("a wrong index", ret)
		}
	}
	return hs
}

var _ = fmt.Sprint
