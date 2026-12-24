// A throwaway stand-in, so that the checks can be run before there is anything to check. Not a model of how to build it.
// FAKE_FAULT names one deliberate fault.
package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"

	"go.starlark.net/starlark"
)

//go:embed canvas.star
var canvasSrc string

//go:embed outbox.star
var outboxSrc string
var FAULT = os.Getenv("FAKE_FAULT")

type M = map[string]any
type L = []any
type H struct {
	V any
	P []string
}
type X struct {
	N         int
	F, X, Z   string
	After, Of int
	ID        string
}
type Held struct {
	H   string // "" is empty
	Act int
}
type Entry struct {
	hs []any
	xs []X
}

func sum(b string) string { s := sha256.Sum256([]byte(b)); return hex.EncodeToString(s[:]) }
func (h *H) json() M      { return M{"value": h.V, "parts": h.P} }
func (h *H) name() string { return "h/" + sum(canon(h.json())) }

type Sup struct {
	mu      sync.Mutex
	handles map[string]*H
	xs      []X
	next    map[int]int
	outs    map[int]string
	ids     map[string]int
	now     map[string]string // core -> state
	places  map[string]map[string]Held
	order   map[string][]string
	coreOf  map[string]string
	acts    map[int]string // act -> state
	shown   map[string]map[string]int
	f       *os.File
	path    string
	size    int64
	synced  int64
	seq     int
	syncs   int
	crash   int
	steps   int
	lose    bool
	cores   map[string]string
	grants  []grant
	wg      sync.WaitGroup
	outMu   sync.Mutex
}
type grant struct {
	Actor, Name string
	Command     []string
}

func newSup() *Sup {
	return &Sup{handles: map[string]*H{}, next: map[int]int{}, outs: map[int]string{}, ids: map[string]int{}, now: map[string]string{}, places: map[string]map[string]Held{}, order: map[string][]string{}, coreOf: map[string]string{}, acts: map[int]string{}, shown: map[string]map[string]int{}, cores: map[string]string{"canvas": canvasSrc, "outbox": outboxSrc}}
}
func (s *Sup) step() {
	s.steps++
	if s.steps == s.crash {
		if s.lose {
			s.f.Truncate(s.synced)
		}
		syscall.Kill(os.Getpid(), syscall.SIGKILL)
		select {}
	}
}
func (s *Sup) write(b string) {
	s.step()
	if _, e := s.f.WriteAt([]byte(b), s.size); e != nil {
		fatal(e)
	}
	s.size += int64(len(b))
	s.step()
}
func (s *Sup) sync() {
	s.step()
	if e := s.f.Sync(); e != nil {
		fatal(e)
	}
	s.synced = s.size
	s.syncs++
	s.step()
}
func fatal(e error) { fmt.Fprintln(os.Stderr, "skai3:", e); os.Exit(1) }

func op(n string) *H { return &H{M{"supervisor": n}, []string{}} }

var nothing = &H{nil, []string{}}

func (s *Sup) add(e *Entry, h *H) string {
	n := h.name()
	if _, ok := s.handles[n]; !ok {
		s.handles[n] = h
		e.hs = append(e.hs, h.json())
	}
	return n
}
func (s *Sup) commit(e *Entry, sync bool) {
	xs := L{}
	for _, x := range e.xs {
		m := M{"n": x.N}
		for k, v := range map[string]string{"f": x.F, "x": x.X, "z": x.Z, "id": x.ID} {
			if v != "" {
				m[k] = v
			}
		}
		if x.After > 0 {
			m["after"] = x.After
		}
		if x.Of > 0 {
			m["of"] = x.Of
		}
		xs = append(xs, m)
	}
	s.seq++
	if e.hs == nil {
		e.hs = L{}
	}
	if FAULT == "short-output" && len(e.hs) > 3 {
		e.hs = e.hs[:len(e.hs)-1]
	}
	b := canon(M{"seq": s.seq, "handles": e.hs, "crossings": xs})
	s.write(sum(b) + " " + b + "\n")
	if sync {
		s.sync()
	}
	*e = Entry{}
}
func (s *Sup) cross(e *Entry, x X) int {
	x.N = len(s.xs) + 1
	e.xs = append(e.xs, x)
	if err := s.apply(x); err != nil {
		fatal(err)
	}
	return x.N
}
func (s *Sup) core(state string) string {
	if c, ok := s.coreOf[state]; ok {
		return c
	}
	if h := s.handles[state]; h != nil {
		if m, ok := h.V.(M); ok && len(m) == 1 {
			if c, ok := m["state"].(string); ok {
				return c
			}
		}
	}
	return ""
}
func space(core string) string {
	if FAULT == "shared-state" {
		return "canvas"
	}
	return core
}
func (s *Sup) state(e *Entry, core string) string {
	if n, ok := s.now[space(core)]; ok {
		return n
	}
	return s.add(e, &H{M{"state": space(core)}, []string{}})
}

// The one way anything known about the log is made, live and on opening.
func (s *Sup) apply(x X) error {
	s.xs = append(s.xs, x)
	if x.Of > 0 {
		s.outs[x.Of] = x.Z
		return nil
	}
	if x.After > 0 {
		s.next[x.After] = x.N
	}
	f := s.handles[x.F]
	if x.ID != "" {
		s.ids[x.ID] = x.N
		return nil
	}
	m, _ := f.V.(M)
	switch m["supervisor"] {
	case "look":
		by := s.handles[x.X].V.(M)["to"].(string)
		s.show(by, x.Z, x.N)
	case "put":
		in := s.handles[x.X]
		z := s.handles[x.Z]
		if zm := z.V.(M); zm["failed"] != nil {
			return nil
		}
		core := s.core(in.P[0])
		if now, ok := s.now[core]; ok && now != in.P[0] || !ok && len(s.handles[in.P[0]].P) > 0 || z.P[0] != in.P[0] {
			return fmt.Errorf("crossing %d: a put that does not follow the state", x.N)
		}
		v := z.V.(M)
		n := num2int(v["act"])
		s.now[core], s.coreOf[x.Z], s.acts[n] = x.Z, core, x.Z
		if s.places[core] == nil {
			s.places[core] = map[string]Held{}
		}
		put := v["put"].(M)
		for _, p := range keysOf(put) {
			h := held(put[p].(L)[1], z.P)
			s.places[core][p] = h
			seen := h.H == ""
			for _, o := range s.order[core] {
				seen = seen || o == p
			}
			if !seen {
				s.order[core] = append(s.order[core], p)
			}
		}
		by := v["by"].(string)
		if _, ok := s.shown[by][in.P[0]]; ok || FAULT == "always-shown" {
			s.show(by, x.Z, x.N)
		}
	}
	return nil
}
func (s *Sup) show(by, st string, n int) {
	if s.shown[by] == nil {
		s.shown[by] = map[string]int{}
	}
	if _, ok := s.shown[by][st]; !ok {
		s.shown[by][st] = n
	}
}
func num2int(v any) int {
	switch v := v.(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return 0
}
func held(v any, parts []string) Held {
	l := v.(L)
	if l[0] == nil {
		return Held{"", num2int(l[1])}
	}
	return Held{parts[num2int(l[0])], num2int(l[1])}
}

// Starlark.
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
	case []string:
		l := []starlark.Value{}
		for _, x := range v {
			l = append(l, starlark.String(x))
		}
		return starlark.NewList(l)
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
	if deep > 200 {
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
	}
	return nil, bad
}
func failed(why string, ret starlark.Value) []*H {
	m := M{"failed": why}
	if ret != nil && ret != starlark.None {
		if j, e := fromStar(ret, 0); e == nil {
			m["returned"] = j
		} else {
			m["returned"] = strings.ToValidUTF8(ret.String(), "?")
		}
	}
	return []*H{{m, []string{}}}
}

// Runs a core. The last handle is its output, those before it are new parts.
func (s *Sup) runCore(name, source, x string) []*H {
	in := s.handles[x]
	known := map[string]bool{}
	parts := L{}
	for _, p := range in.P {
		h := s.handles[p]
		known[p] = true
		for _, q := range h.P {
			known[q] = true
		}
		parts = append(parts, M{"handle": p, "value": h.V, "parts": h.P})
	}
	th := &starlark.Thread{Print: func(*starlark.Thread, string) {}}
	if FAULT == "prints" {
		th.Print = func(_ *starlark.Thread, m string) { fmt.Println(m) }
	}
	th.SetMaxExecutionSteps(1000000)
	g, err := starlark.ExecFile(th, name+".star", source, nil)
	if err != nil {
		return failed(err.Error(), nil)
	}
	fn, ok := g["run"].(starlark.Callable)
	if !ok {
		return failed("no run", nil)
	}
	ret, err := starlark.Call(th, fn, starlark.Tuple{toStar(M{"value": in.V, "parts": parts})}, nil)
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
		if !a || !b {
			return "", errors.New("not a handle")
		}
		h := &H{val, []string{}}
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

func reads(v any) ([]string, bool) {
	m, ok := v.(M)
	if !ok || len(m) != 1 {
		return nil, false
	}
	l, ok := m["read"].(L)
	if !ok {
		return nil, false
	}
	ps := []string{}
	for _, x := range l {
		p, ok := x.(string)
		if !ok {
			return nil, false
		}
		ps = append(ps, p)
	}
	sort.Strings(ps)
	return ps, true
}
func changes(v any) (int, bool) {
	m, ok := v.(M)
	if !ok || len(m) != 1 {
		return 0, false
	}
	f, ok := m["change"].(float64)
	return int(f), ok && f == math.Trunc(f)
}

type list struct{ p []string }

func (l *list) at(h string) any {
	if h == "" {
		return nil
	}
	for i, x := range l.p {
		if x == h {
			return i
		}
	}
	l.p = append(l.p, h)
	return len(l.p) - 1
}
func (s *Sup) doRead(core string, ps []string) *H {
	l, v := &list{[]string{}}, M{}
	for _, p := range ps {
		h := s.places[core][p]
		v[p] = L{l.at(h.H), h.Act}
	}
	return &H{v, l.p}
}
func (s *Sup) doChange(core string, n int) *H {
	if st, ok := s.acts[n]; ok && s.coreOf[st] == core {
		return s.handles[st]
	}
	return nothing
}
func (s *Sup) doPut(core string, in *H, coreRan bool) *H {
	fail := func(w string) *H { return &H{M{"failed": w}, []string{}} }
	v := in.V.(M)
	n, by := num2int(v["act"]), v["by"].(string)
	last := map[string]Held{}
	for _, r := range in.P[2:] {
		h := s.handles[r]
		for p, x := range h.V.(M) {
			last[p] = held(x, h.P)
		}
	}
	for p, h := range last {
		if s.places[core][p] != h && FAULT != "no-put-recheck" {
			return fail(p + " changed")
		}
	}
	out := s.handles[in.P[1]]
	put := out.V.(M)["put"].(M)
	to := map[string]Held{}
	names := []string{}
	for raw, x := range put {
		name := strings.ReplaceAll(raw, "*", fmt.Sprint("#", n))
		_, known := s.places[core][name]
		if c := utf8.RuneCountInString(raw); c < 1 || c > 100 {
			return fail("the length of a name")
		}
		if !known && strings.Contains(raw, "#") && FAULT != "any-name" {
			return fail("# in a name")
		}
		if _, twice := to[name]; twice {
			return fail("a name twice")
		}
		h := Held{"", n}
		if l, ok := x.(L); ok {
			h = held(l, out.P)
			if h.Act < 0 || h.Act > n {
				return fail("no such act")
			}
		} else if x != nil {
			h.H = out.P[num2int(x)]
		}
		to[name] = h
		names = append(names, name)
	}
	sort.Strings(names)
	l, ps := &list{[]string{in.P[0]}}, M{}
	for _, p := range names {
		w := s.places[core][p]
		a := L{l.at(w.H), w.Act}
		ps[p] = L{a, L{l.at(to[p].H), to[p].Act}}
	}
	return &H{M{"act": n, "by": by, "put": ps}, l.p}
}

// An action under way.
type Act struct {
	n, last          int
	by, core, coreH  string
	f, x, z, mem     string
	asks             int
	reads            []string
	id, req, started string
	pending          []M
}

func (s *Sup) coreCross(e *Entry, a *Act) *H {
	src := s.handles[a.coreH].V.(M)["source"].(string)
	x := s.add(e, &H{"step", []string{a.mem, a.f, a.x, a.z}})
	hs := s.runCore(a.core, src, x)
	z := ""
	for _, h := range hs {
		z = s.add(e, h)
	}
	a.last = s.cross(e, X{F: a.coreH, X: x, Z: z, After: a.last})
	if FAULT == "partial-publish" {
		s.commit(e, true)
	}
	return hs[len(hs)-1]
}

// Goes on until the action ends (true) or has started a command.
func (s *Sup) goOn(e *Entry, a *Act) (bool, *grant) {
	for {
		out := s.coreCross(e, a)
		m := out.V.(M)
		if m["failed"] != nil {
			break
		}
		if ask, ok := m["ask"].(string); ok {
			a.asks++
			a.mem, a.req = out.P[0], out.P[1]
			q := s.handles[a.req]
			sup := func(f string, x *H, z *H) {
				a.f, a.x, a.z = s.add(e, op(f)), s.add(e, x), s.add(e, z)
				a.last = s.cross(e, X{F: a.f, X: a.x, Z: a.z, After: a.last})
			}
			auth := func(k, why string) {
				sup("authority", &H{M{"actor": a.by, "asked": ask}, []string{a.req}}, &H{M{k: why}, []string{}})
			}
			if a.asks > 100 {
				auth("failed", "too many asks")
				break
			}
			core := space(a.core)
			if ask == "read" {
				if ps, ok := reads(q.V); ok {
					z := s.doRead(core, ps)
					sup("read", &H{"now", []string{s.state(e, a.core), a.req}}, z)
					a.reads = append(a.reads, a.z)
				} else {
					auth("denied", "makes no sense")
				}
				continue
			}
			if ask == "change" {
				if n, ok := changes(q.V); ok {
					sup("change", &H{"now", []string{s.state(e, a.core), a.req}}, s.doChange(core, n))
				} else {
					auth("denied", "makes no sense")
				}
				continue
			}
			var g *grant
			for i := range s.grants {
				if s.grants[i].Name == ask && (s.grants[i].Actor == a.by || FAULT == "any-actor") {
					g = &s.grants[i]
				}
			}
			if g == nil {
				auth("denied", "not granted")
				continue
			}
			a.f, a.x = s.add(e, &H{M{"command": g.Command, "name": g.Name}, []string{}}), a.req
			a.last = s.cross(e, X{F: a.f, X: a.x, After: a.last})
			s.commit(e, FAULT != "no-sync-before-command")
			return false, g
		}
		if p, _ := m["put"].(M); len(p) > 0 {
			ps := append([]string{s.state(e, a.core), out.name()}, a.reads...)
			if FAULT == "one-read" && len(a.reads) > 1 {
				ps = ps[:3]
			}
			x := s.add(e, &H{M{"act": a.n, "by": a.by}, ps})
			z := s.add(e, s.doPut(space(a.core), s.handles[x], false))
			s.cross(e, X{F: s.add(e, op("put")), X: x, Z: z, After: a.last})
		}
		break
	}
	s.commit(e, FAULT != "answer-before-sync")
	return true, nil
}
func runCommand(g *grant, in string) *H {
	c := exec.Command(g.Command[0], g.Command[1:]...)
	var o, e bytes.Buffer
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(in), &o, &e
	err := c.Run()
	var ee *exec.ExitError
	if err != nil && (!errors.As(err, &ee) || ee.ExitCode() < 0) {
		return &H{M{"unrun": err.Error()}, []string{}}
	}
	v, jerr := parse(o.String())
	if jerr != nil {
		v = strings.ToValidUTF8(o.String(), "\uFFFD")
	}
	return &H{M{"exit": c.ProcessState.ExitCode(), "output": v, "stderr": strings.ToValidUTF8(e.String(), "\uFFFD")}, []string{}}
}

// The answer to act n, from the log.
func (s *Sup) answer(id string, n int) M {
	a := s.xs[n-1]
	by := s.handles[a.F].V.(M)["actor"].(string)
	r := M{"id": id, "act": n}
	last := n
	var out *H
	for {
		x := s.xs[last-1]
		if x.Z == "" && s.outs[last] == "" {
			r["unresolved"] = last
			return r
		}
		if nx := s.next[last]; nx > 0 {
			if m, ok := s.handles[s.xs[nx-1].Z]; ok {
				if v, ok := m.V.(M); ok && v["done"] != nil {
					out = m
				} else if _, ok := v["done"]; ok {
					out = m
				}
			}
			last = nx
			continue
		}
		break
	}
	z := s.handles[s.xs[last-1].Z]
	if m := z.V.(M); m["failed"] != nil {
		r["failed"] = m["failed"]
		return r
	}
	r["done"], r["state"], r["frame"] = out.V.(M)["done"], nil, a.X
	if st, ok := s.acts[n]; ok {
		r["state"] = st
		if k, ok := s.shown[by][s.handles[st].P[0]]; ok && (k < last || FAULT == "frame-now") || FAULT == "always-shown" {
			r["frame"] = st
		}
	}
	return r
}
func (s *Sup) reply(m M) {
	s.outMu.Lock()
	defer s.outMu.Unlock()
	s.step()
	os.Stdout.WriteString(canon(m) + "\n")
	s.step()
}
func size(v any, max int) (string, bool) {
	t, ok := v.(string)
	n := utf8.RuneCountInString(t)
	return t, ok && n >= 1 && n <= max
}

func (s *Sup) handle(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v, err := parse(line)
	m, ok := v.(M)
	if err != nil || !ok {
		var loose struct{ Id any }
		json.Unmarshal([]byte(line), &loose)
		s.reply(M{"id": loose.Id, "error": "not JSON"})
		return
	}
	bad := func(w string) { s.reply(M{"id": m["id"], "error": w}) }
	id, ok := size(m["id"], 200)
	if !ok {
		bad("id")
		return
	}
	switch m["op"] {
	case "stats":
		n := 0
		open := L{}
		for _, x := range s.xs {
			n++
			if x.Z == "" && s.outs[x.N] == "" {
				open = append(open, x.N)
			}
		}
		s.reply(M{"id": id, "syncs": s.syncs, "bytes": float64(s.size), "entries": s.seq, "crossings": n, "open": open})
		return
	case "look", "act":
	default:
		bad("no such op")
		return
	}
	by, ok := size(m["by"], 100)
	core, ok2 := m["core"].(string)
	if _, known := s.cores[core]; !ok || !ok2 || !known {
		bad("by or core")
		return
	}
	e := &Entry{}
	if m["op"] == "look" {
		st := ""
		if w, has := m["state"]; has && w != nil {
			t, _ := w.(string)
			if s.core(t) != space(core) || s.handles[t] == nil {
				bad("not a state of this core")
				return
			}
			st = t
		} else {
			st = s.state(e, core)
		}
		x := s.add(e, &H{M{"to": by}, []string{st}})
		s.cross(e, X{F: s.add(e, op("look")), X: x, Z: st})
		s.commit(e, true)
		s.reply(s.lookAnswer(id, by, st))
		return
	}
	made, _ := m["made"].(M)
	val, has := made["value"]
	h := &H{val, []string{}}
	if !has {
		bad("made")
		return
	}
	if ps, has := made["parts"]; has {
		l, ok := ps.(L)
		if !ok {
			bad("parts")
			return
		}
		for _, p := range l {
			n, ok := p.(string)
			if !ok || s.handles[n] == nil {
				bad("a part that was not recorded")
				return
			}
			h.P = append(h.P, n)
		}
	}
	frame, _ := m["frame"].(string)
	if n, ok := s.ids[id]; ok {
		x := s.xs[n-1]
		if (x.F != (&H{M{"actor": by}, []string{}}).name() || x.X != frame || x.Z != h.name() || s.core(frame) != space(core)) && FAULT != "id-reuse" {
			bad("the id was used for something else")
			return
		}
		if FAULT == "retry-reruns" {
			if u := s.answer(id, n)["unresolved"]; u != nil {
				st := s.xs[u.(int)-1]
				for i := range s.grants {
					if s.grants[i].Name == s.handles[st.F].V.(M)["name"] {
						runCommand(&s.grants[i], canon(s.handles[st.X].json()))
					}
				}
			}
		}
		s.reply(s.answer(id, n))
		return
	}
	if _, ok := s.shown[by][frame]; (!ok && FAULT != "any-frame") || s.core(frame) != space(core) || s.handles[frame] == nil {
		bad("a frame it was not shown")
		return
	}
	a := &Act{by: by, core: core, id: id, x: frame}
	a.f, a.z = s.add(e, &H{M{"actor": by}, []string{}}), s.add(e, h)
	a.n = s.cross(e, X{F: a.f, X: a.x, Z: a.z, ID: id})
	a.last = a.n
	if FAULT == "partial-publish" {
		s.commit(e, true)
	}
	a.mem = s.add(e, nothing)
	a.coreH = s.add(e, &H{M{"core": core, "source": s.cores[core]}, []string{}})
	s.carry(e, a)
}
func (s *Sup) carry(e *Entry, a *Act) {
	done, g := s.goOn(e, a)
	if done {
		s.reply(s.answer(a.id, a.n))
		if FAULT == "answer-before-sync" {
			s.sync()
		}
		return
	}
	in := canon(s.handles[a.req].json())
	s.wg.Add(1)
	work := func(lock bool) {
		s.step()
		z := runCommand(g, in)
		if lock {
			s.mu.Lock()
			defer s.mu.Unlock()
		}
		s.step()
		e := &Entry{}
		a.z = s.add(e, z)
		s.cross(e, X{Of: a.last, Z: a.z})
		s.carry(e, a)
		s.wg.Done()
	}
	if FAULT == "slow-blocks" {
		work(false)
	} else {
		go work(true)
	}
}
func (s *Sup) lookAnswer(id, by, st string) M {
	chain := []*H{}
	for h := s.handles[st]; len(h.P) > 0; h = s.handles[h.P[0]] {
		chain = append(chain, h)
	}
	places, order, mine := map[string]string{}, []string{}, L{}
	for i := len(chain) - 1; i >= 0; i-- {
		v := chain[i].V.(M)
		if v["by"] == by {
			mine = append(mine, v["act"])
		}
		put := v["put"].(M)
		for _, p := range keysOf(put) {
			h := held(put[p].(L)[1], chain[i].P).H
			_, was := places[p]
			if !was && (h != "" || FAULT == "order-by-put") {
				order = append(order, p)
				was = true
			}
			if was {
				places[p] = h
			}
			if h == "" && FAULT == "order-forgets" {
				for i, o := range order {
					if o == p {
						order = append(order[:i:i], order[i+1:]...)
						break
					}
				}
				delete(places, p)
			}
		}
	}
	if FAULT == "mine-forgets" && s.syncs < len(chain) {
		mine = L{}
	}
	ps, hs := L{}, M{}
	var walk func(n string)
	walk = func(n string) {
		if _, ok := s.coreOf[n]; ok || hs[n] != nil {
			return
		}
		h := s.handles[n]
		hs[n] = h.json()
		for _, p := range h.P {
			walk(p)
		}
	}
	for _, p := range order {
		if places[p] != "" {
			ps = append(ps, L{p, places[p]})
			walk(places[p])
		}
	}
	return M{"id": id, "state": st, "places": ps, "mine": mine, "handles": hs}
}

// Reading a log.
var errHeader = errors.New("not a skai3 log")

func load(b []byte, each func(M) error) (good int, seq int, err error) {
	for n := 0; ; n++ {
		i := bytes.IndexByte(b[good:], '\n')
		if i < 0 {
			return good, seq, nil
		}
		l := string(b[good : good+i])
		if n == 0 {
			if l != "skai3-log-v1" {
				return 0, 0, errHeader
			}
		} else {
			if len(l) < 66 || l[64] != ' ' || sum(l[65:]) != l[:64] {
				return 0, 0, fmt.Errorf("line %d is damaged", n+1)
			}
			v, e := parse(l[65:])
			m, ok := v.(M)
			if e != nil || !ok || num2int(m["seq"]) != n {
				return 0, 0, fmt.Errorf("line %d is not entry %d", n+1, n)
			}
			seq = n
			if e := each(m); e != nil {
				return 0, 0, e
			}
		}
		good += i + 1
	}
}
func str(v any) string { t, _ := v.(string); return t }
func (s *Sup) take(m M, cb func(X) error) error {
	for _, h := range m["handles"].(L) {
		o := h.(M)
		n := &H{o["value"], []string{}}
		for _, p := range o["parts"].(L) {
			if s.handles[str(p)] == nil {
				return errors.New("a part that was not recorded")
			}
			n.P = append(n.P, str(p))
		}
		s.handles[n.name()] = n
	}
	for _, c := range m["crossings"].(L) {
		o := c.(M)
		x := X{num2int(o["n"]), str(o["f"]), str(o["x"]), str(o["z"]), num2int(o["after"]), num2int(o["of"]), str(o["id"])}
		if x.N != len(s.xs)+1 {
			return errors.New("crossings do not count up")
		}
		for _, h := range []string{x.F, x.X, x.Z} {
			if h != "" && s.handles[h] == nil {
				return errors.New("a crossing of something not recorded")
			}
		}
		if e := cb(x); e != nil {
			return e
		}
	}
	return nil
}

func verify(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		fatal(err)
	}
	s := newSup()
	type act struct {
		by, core, id      string
		mem, f, x, z, ask string
		req, out          string
		reads             []string
		n, want           int // what must follow: 0 core, 1 answer, 2 put, 3 nothing
	}
	owner := map[int]*act{}
	checked, differ, broken := 0, 0, 0
	say := func(m M) { fmt.Println(canon(m)) }
	_, _, err = load(b, func(m M) error {
		return s.take(m, func(x X) error {
			brk := func(w string) { broken++; say(M{"n": x.N, "broken": w}) }
			again := func(z string) {
				checked++
				if z != x.Z && FAULT != "verify-blind" {
					differ++
					say(M{"n": x.N, "recorded": x.Z, "again": z})
				}
			}
			defer func() { s.apply(x) }()
			if x.Of > 0 {
				a := owner[x.Of]
				st := s.xs[x.Of-1]
				a.f, a.x, a.z, a.want = st.F, st.X, x.Z, 0
				return nil
			}
			f, _ := s.handles[x.F].V.(M)
			in := s.handles[x.X]
			if x.ID != "" {
				a := &act{by: str(f["actor"]), core: s.core(x.X), id: x.ID, n: x.N, mem: nothing.name(), f: x.F, x: x.X, z: x.Z}
				owner[x.N] = a
				return nil
			}
			if f["supervisor"] == "look" {
				again(in.P[0])
				return nil
			}
			a := owner[x.After]
			if a == nil {
				brk("follows from nothing")
				return nil
			}
			owner[x.N] = a
			now := s.now[a.core]
			if now == "" {
				now = (&H{M{"state": a.core}, []string{}}).name()
			}
			if FAULT == "verify-blind" {
				brk = func(string) {}
			}
			switch {
			case f["core"] != nil:
				if a.want != 0 || in.name() != (&H{"step", []string{a.mem, a.f, a.x, a.z}}).name() {
					brk("another step")
				}
				hs := s.runCore(str(f["core"]), str(f["source"]), x.X)
				again(hs[len(hs)-1].name())
				z := s.handles[x.Z]
				v, _ := z.V.(M)
				a.want = 3
				if v["ask"] != nil && len(z.P) == 2 {
					a.want, a.ask, a.mem, a.req = 1, str(v["ask"]), z.P[0], z.P[1]
				} else if p, _ := v["put"].(M); len(p) > 0 {
					a.want, a.out = 2, x.Z
				}
			case f["supervisor"] == "put":
				if a.want != 2 || in.name() != (&H{M{"act": a.n, "by": a.by}, append([]string{now, a.out}, a.reads...)}).name() {
					brk("another put")
				}
				again(s.doPut(a.core, in, true).name())
				a.want = 3
			case f["supervisor"] == "read" || f["supervisor"] == "change":
				if a.want != 1 || f["supervisor"] != a.ask || in.name() != (&H{"now", []string{now, a.req}}).name() {
					brk("another request")
				}
				if len(in.P) == 2 {
					if ps, ok := reads(s.handles[in.P[1]].V); ok && a.ask == "read" {
						again(s.doRead(a.core, ps).name())
						a.reads = append(a.reads, x.Z)
					} else if n, ok := changes(s.handles[in.P[1]].V); ok {
						again(s.doChange(a.core, n).name())
					}
				}
				a.f, a.x, a.z, a.want = x.F, x.X, x.Z, 0
			case f["supervisor"] == "authority":
				if a.want != 1 || in.name() != (&H{M{"actor": a.by, "asked": a.ask}, []string{a.req}}).name() {
					brk("another request")
				}
				a.f, a.x, a.z, a.want = x.F, x.X, x.Z, 0
			default:
				if a.want != 1 || x.X != a.req || f["name"] != a.ask {
					brk("another request")
				}
			}
			return nil
		})
	})
	if err != nil {
		fatal(err)
	}
	open := L{}
	for _, x := range s.xs {
		if x.Z == "" && s.outs[x.N] == "" {
			open = append(open, x.N)
		}
	}
	say(M{"checked": checked, "differ": differ, "broken": broken, "open": open})
	if differ+broken > 0 {
		os.Exit(1)
	}
}
func index(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		fatal(err)
	}
	s := newSup()
	if _, _, err = load(b, func(m M) error { return s.take(m, s.apply) }); err != nil {
		fatal(err)
	}
	seen := map[string]L{}
	keys := []string{}
	for _, x := range s.xs {
		if x.Of > 0 {
			continue
		}
		z := any(x.Z)
		if x.Z == "" {
			if z = nil; s.outs[x.N] != "" {
				z = s.outs[x.N]
			}
		}
		k := x.F + " " + x.X
		if seen[k] == nil {
			keys = append(keys, k)
		}
		seen[k] = append(seen[k], M{"n": x.N, "z": z})
	}
	for _, k := range keys {
		f, x, _ := strings.Cut(k, " ")
		fmt.Println(canon(M{"f": f, "x": x, "observed": seen[k]}))
	}
}

func main() {
	if len(os.Args) == 3 && os.Args[1] == "verify" {
		verify(os.Args[2])
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "index" {
		index(os.Args[2])
		return
	}
	s := newSup()
	coresDir, grantsFile := "", ""
	for i := 1; i < len(os.Args); i++ {
		next := func() string {
			if i++; i >= len(os.Args) {
				fatal(errors.New("a flag without its value"))
			}
			return os.Args[i]
		}
		switch os.Args[i] {
		case "-log":
			s.path = next()
		case "-cores":
			coresDir = next()
		case "-grants":
			grantsFile = next()
		case "-crash-at":
			fmt.Sscan(next(), &s.crash)
		case "-lose-unsynced":
			s.lose = true
		default:
			fatal(errors.New("unknown flag"))
		}
	}
	if s.path == "" {
		fatal(errors.New("-log is needed"))
	}
	switch FAULT {
	case "undo-any":
		s.cores["canvas"] = strings.Replace(canvasSrc, `if s == None or s["by"] != mem["by"]:`, `if s == None:`, 1)
	case "undo-left":
		s.cores["canvas"] = strings.Replace(canvasSrc, `if here != left or act != now[1]:`, `if here != left:`, 1)
	case "race-presence":
		s.cores["canvas"] = strings.Replace(canvasSrc, `if i == None or z["parts"][i] != memory["parts"][1 + k]:`, `if i == None:`, 1)
	case "stroke-grows":
		s.cores["canvas"] = strings.Replace(canvasSrc, `return out({"landed": "*"}, {"*": 0}, [z["handle"]]) if mark(v) else no`, `return ask("change", {"change": 0}, {"by": "x" * 200 * len(x["parts"])}, []) if False else out({"landed": "*"}, {"*": 0}, [z["handle"], {"value": "x" * (x["value"].get("act", 0) // 5), "parts": []}])`, 1)
	}
	if coresDir != "" {
		fs, _ := filepath.Glob(filepath.Join(coresDir, "*.star"))
		for _, f := range fs {
			b, e := os.ReadFile(f)
			if e != nil {
				fatal(e)
			}
			s.cores[strings.TrimSuffix(filepath.Base(f), ".star")] = string(b)
		}
	}
	if grantsFile != "" {
		b, e := os.ReadFile(grantsFile)
		if e == nil {
			e = json.Unmarshal(b, &s.grants)
		}
		if e != nil {
			fatal(e)
		}
		for _, g := range s.grants {
			if g.Name == "read" || g.Name == "change" || len(g.Command) == 0 {
				fatal(errors.New("a bad grant"))
			}
		}
	}
	f, err := os.OpenFile(s.path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		fatal(err)
	}
	s.f = f
	if FAULT != "no-lock" {
		if e := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
			fatal(errors.New("the log has a supervisor"))
		}
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		fatal(err)
	}
	good, seq, err := load(b, func(m M) error { return s.take(m, s.apply) })
	if err != nil && FAULT != "opens-damage" {
		fatal(err)
	}
	s.seq, s.size, s.synced = seq, int64(good), int64(good)
	if good < len(b) {
		fmt.Fprintln(os.Stderr, "skai3: the last line was cut short")
		if FAULT != "no-cut" {
			if e := os.WriteFile(s.path+".cut", b[good:], 0o600); e != nil {
				fatal(e)
			}
		}
		if e := f.Truncate(int64(good)); e != nil {
			fatal(e)
		}
	}
	if good == 0 {
		s.write("skai3-log-v1\n")
	}
	s.sync()
	in := bufio.NewReaderSize(os.Stdin, 1<<20)
	for {
		l, e := in.ReadString('\n')
		if strings.TrimSpace(l) != "" {
			s.handle(strings.TrimRight(l, "\r\n"))
		}
		if e != nil {
			break
		}
	}
	s.wg.Wait()
}
