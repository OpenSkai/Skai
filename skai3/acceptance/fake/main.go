// A throwaway stand-in, so that the checks can be run before there is anything to check. Not a model of how to build it.
// FAKE_FAULT names one deliberate fault.
package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

//go:embed canvas.star
var canvasSrc string

//go:embed outbox.star
var outboxSrc string
var FAULT = os.Getenv("FAKE_FAULT")

const maxLine = 4 << 20

type M = map[string]any
type L = []any
type H struct {
	V  any
	P  []string
	nm string
}
type X struct {
	N              int
	F, X, Z        string
	After, Of      int
	ID, Session    string
	Delivery, Base int
}
type Held struct {
	H   string // "" is empty
	Act int
}
type Entry struct {
	hs []any
	xs []X
}
type Change struct {
	place    string
	was, now Held
}
type Past struct {
	state, by string
	act       int
	ch        []Change
}
type Core struct {
	name   string
	now    string
	places map[string]Held
	held   map[string]bool
	rank   map[string]int
	hist   []Past
	idx    map[string]int // state -> how many of hist made it
}
type View struct {
	n         int
	sess      string
	to        string
	state     string
	core      string
	follow    bool
	x         string
	installed bool
	base      int
}
type Follow struct{ out, last int }
type Sess struct {
	name, actor string
	conn        *Conn
	follows     map[string]*Follow
	ended       bool
}
type Config struct {
	cores    map[string]string
	commands map[string]string
	edits    map[string]bool
	studio   string
	actor    string
	log      string
}
type grant struct {
	Actor, Name string
	Command     []string
	Edit        string
}

func sum(b string) string { s := sha256.Sum256([]byte(b)); return hex.EncodeToString(s[:]) }
func (h *H) json() M {
	if h.P == nil {
		h.P = []string{}
	}
	return M{"value": h.V, "parts": h.P}
}
func (h *H) name() string {
	if h.nm == "" {
		h.nm = "h/" + sum(canon(h.json()))
	}
	return h.nm
}
func mk(v any, p ...string) *H { return &H{V: v, P: append([]string{}, p...)} }
func op(n string) *H           { return mk(M{"supervisor": n}) }

var nothing = mk(nil)

type Sup struct {
	handles  map[string]*H
	xs       []X
	next     map[int]int
	outs     map[int]string
	ids      map[string]int
	cores    map[string]*Core
	coreOf   map[string]string
	acts     map[int]string
	views    map[int]*View
	sessions map[string]*Sess
	order    []*Sess
	config   string
	cfg      Config
	identity string
	w        *Worker

	f              *os.File
	path           string
	size, synced   int64
	seq, syncs     int
	crash, steps   int
	lose           bool
	stepMu         sync.Mutex
	pending        []int
	jobs           []func()
	jobMu          sync.Mutex
	jobCond        *sync.Cond
	waiting        map[string]int // acts of an actor that wait for a command
	running        int
	ending         bool
	code           int
	conns          []*Conn
	studio         []string
	starts         int
	unfinishedView bool
}

func newSup() *Sup {
	s := &Sup{handles: map[string]*H{}, next: map[int]int{}, outs: map[int]string{}, ids: map[string]int{}, cores: map[string]*Core{}, coreOf: map[string]string{}, acts: map[int]string{}, views: map[int]*View{}, sessions: map[string]*Sess{}, waiting: map[string]int{}, w: &Worker{}}
	s.jobCond = sync.NewCond(&s.jobMu)
	return s
}
func fatal(e error) { fmt.Fprintln(os.Stderr, "skai3:", e); os.Exit(1) }

// --- the file
func (s *Sup) step() {
	s.stepMu.Lock()
	defer s.stepMu.Unlock()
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
func (s *Sup) add(e *Entry, h *H) string {
	n := h.name()
	if _, ok := s.handles[n]; !ok {
		s.handles[n] = h
		e.hs = append(e.hs, h.json())
	}
	return n
}
func (x X) json() M {
	m := M{"n": x.N}
	for k, v := range map[string]string{"f": x.F, "x": x.X, "z": x.Z, "id": x.ID, "session": x.Session} {
		if v != "" {
			m[k] = v
		}
	}
	for k, v := range map[string]int{"after": x.After, "of": x.Of, "delivery": x.Delivery, "base": x.Base} {
		if v > 0 {
			m[k] = v
		}
	}
	return m
}
func (s *Sup) commit(e *Entry, sync bool) {
	if len(e.xs) == 0 {
		return
	}
	xs := L{}
	for _, x := range e.xs {
		xs = append(xs, x.json())
	}
	s.seq++
	if e.hs == nil {
		e.hs = L{}
	}
	if FAULT == "stroke-grows" {
		e.hs = append(e.hs, mk(M{"grown": strings.Repeat("x", s.seq), "seq": s.seq}).json())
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

// An entry, with the reports that wait first in it. The act that names one of them is the same report.
func (s *Sup) begin(but int) *Entry {
	e := &Entry{}
	for _, n := range s.pending {
		if n == but && FAULT != "report-twice" {
			continue
		}
		v := s.views[n]
		s.cross(e, X{F: s.add(e, mk(M{"page": v.to})), X: v.x, Z: v.state, Session: v.sess, Delivery: n})
	}
	s.pending = nil
	return e
}
func space(core string) string {
	if FAULT == "shared-state" {
		return "canvas"
	}
	return core
}
func (s *Sup) core(name string) *Core {
	c := s.cores[name]
	if c == nil {
		c = &Core{name: name, now: mk(M{"state": name}).name(), places: map[string]Held{}, held: map[string]bool{}, rank: map[string]int{}, idx: map[string]int{}}
		c.idx[c.now] = 0
		s.cores[name], s.coreOf[c.now] = c, name
	}
	return c
}
func (s *Sup) isState(n string) bool {
	if _, ok := s.coreOf[n]; ok {
		return true
	}
	if h := s.handles[n]; h != nil {
		if m, ok := h.V.(M); ok && len(m) == 1 {
			if c, ok := m["state"].(string); ok {
				s.core(c)
				return true
			}
		}
	}
	return false
}
func (s *Sup) state(e *Entry, core string) string {
	c := s.core(space(core))
	if len(c.hist) == 0 {
		return s.add(e, mk(M{"state": c.name}))
	}
	return c.now
}
func heldKey(p string, h Held) string { return p + "\n" + h.H + "\n" + fmt.Sprint(h.Act) }
func (s *Sup) setConfig(z string) {
	h := s.handles[z]
	v := h.V.(M)
	c := Config{cores: map[string]string{}, commands: map[string]string{}, edits: map[string]bool{}, actor: str(v["actor"]), log: str(v["log"])}
	for k, i := range v["cores"].(M) {
		c.cores[k] = h.P[num2int(i)]
	}
	for _, x := range v["commands"].(L) {
		p := h.P[num2int(x.(L)[1])]
		c.commands[str(x.(L)[0])+"\n"+str(s.handles[p].V.(M)["name"])] = p
	}
	for _, x := range v["edits"].(L) {
		c.edits[str(x.(L)[0])+"\n"+str(x.(L)[1])] = true
	}
	if v["studio"] != nil {
		c.studio = h.P[num2int(v["studio"])]
	}
	s.config, s.cfg = z, c
	if s.identity == "" {
		s.identity = c.log
	}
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
	if x.ID != "" {
		s.ids[x.ID] = x.N
		return nil
	}
	m, _ := s.handles[x.F].V.(M)
	open := func(actor string) {
		t := &Sess{name: fmt.Sprint("s", x.N), actor: actor, follows: map[string]*Follow{}}
		s.sessions[t.name] = t
		s.order = append(s.order, t)
	}
	if m["studio"] != nil {
		open(str(s.handles[x.X].V.(M)["to"]))
	}
	switch m["supervisor"] {
	case "boot":
		s.setConfig(x.Z)
	case "session":
		open(str(s.handles[x.X].V.(M)["to"]))
	case "look":
		in := s.handles[x.X]
		if !s.isState(x.Z) {
			return fmt.Errorf("crossing %d: not a state", x.N)
		}
		s.views[x.N] = &View{n: x.N, sess: x.Session, to: str(in.V.(M)["to"]), state: x.Z, core: s.coreOf[x.Z], follow: in.V.(M)["follow"] == true, x: x.X, base: x.Base}
	case "put":
		in, z := s.handles[x.X], s.handles[x.Z]
		v, _ := z.V.(M)
		if v == nil || v["failed"] != nil {
			return nil
		}
		if len(in.P) == 0 || !s.isState(in.P[0]) {
			return fmt.Errorf("crossing %d: a put on no state", x.N)
		}
		c := s.core(s.coreOf[in.P[0]])
		if c.now != in.P[0] || len(z.P) == 0 || z.P[0] != in.P[0] {
			return fmt.Errorf("crossing %d: a put that does not follow the state", x.N)
		}
		p := Past{state: x.Z, by: str(v["by"]), act: num2int(v["act"])}
		put := v["put"].(M)
		for _, k := range keysOf(put) {
			ch := Change{k, held(put[k].(L)[0], z.P), held(put[k].(L)[1], z.P)}
			c.places[k] = ch.now
			if _, ok := c.rank[k]; !ok && (ch.now.H != "" || FAULT == "order-by-put") {
				c.rank[k] = len(c.rank)
			}
			c.held[heldKey(k, ch.now)] = true
			p.ch = append(p.ch, ch)
		}
		c.hist = append(c.hist, p)
		c.now = x.Z
		c.idx[x.Z] = len(c.hist)
		s.coreOf[x.Z], s.acts[p.act] = c.name, x.Z
	}
	return nil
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
func str(v any) string { t, _ := v.(string); return t }
func held(v any, parts []string) Held {
	l := v.(L)
	if l[0] == nil {
		return Held{"", num2int(l[1])}
	}
	return Held{parts[num2int(l[0])], num2int(l[1])}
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

// --- an action. what() says what has to come next, took() what did.
type Act struct {
	n, last            int
	by, core, sess     string
	f, x, z, mem       string
	scene, sceneState  string
	asks               int
	ask, req, cmd, out string
	reads              []string
	id, phase          string
	used               time.Duration
}
type Next struct {
	f, x *H
	z    func() ([]*H, string) // nil if it is a command. The string is why a worker was stopped.
}

func one(h *H) func() ([]*H, string) { return func() ([]*H, string) { return []*H{h}, "" } }
func names(v any, k string) ([]string, bool) {
	m, ok := v.(M)
	if !ok || len(m) != 1 {
		return nil, false
	}
	l, ok := m[k].(L)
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
	return ps, true
}
func answerOf(at func(string) Held, ps []string) *H {
	l, v := &list{[]string{}}, M{}
	m := M{}
	for _, p := range ps {
		m[p] = true
	}
	for _, p := range keysOf(m) {
		h := at(p)
		v[p] = L{l.at(h.H), h.Act}
	}
	return mk(v, l.p...)
}

// What a core's places held after the first k acts.
func (c *Core) at(k int) map[string]Held {
	if k == len(c.hist) {
		return c.places
	}
	m := map[string]Held{}
	for _, p := range c.hist[:k] {
		for _, ch := range p.ch {
			m[ch.place] = ch.now
		}
	}
	return m
}
func (s *Sup) actor(n int) string {
	if n < 1 || n > len(s.xs) {
		return ""
	}
	h := s.handles[s.xs[n-1].F]
	if h == nil {
		return ""
	}
	m, _ := h.V.(M)
	return str(m["actor"])
}

// The changes a put asks for: raw names to what they would hold.
func (s *Sup) wants(a *Act) map[string]Held {
	out, to := s.handles[a.out], map[string]Held{}
	for raw, x := range out.V.(M)["put"].(M) {
		h := Held{"", a.n}
		if l, ok := x.(L); ok {
			h = held(l, out.P)
		} else if x != nil {
			h.H = out.P[num2int(x)]
		}
		to[raw] = h
	}
	return to
}
func (s *Sup) others(a *Act) []string {
	c, m := s.core(space(a.core)), M{}
	for raw, h := range s.wants(a) {
		p := strings.ReplaceAll(raw, "*", fmt.Sprint("#", a.n))
		now := c.places[p]
		if now != h && now.Act != 0 && s.actor(now.Act) != a.by {
			m[p] = true
		}
	}
	if FAULT == "no-edit-grant" {
		return nil
	}
	return keysOf(m)
}
func (s *Sup) what(a *Act) *Next {
	st := s.core(space(a.core))
	now := mk(M{"state": st.name})
	if len(st.hist) > 0 {
		now = s.handles[st.now]
	}
	req := s.handles[a.req]
	switch a.phase {
	case "core":
		src, x := s.handles[s.cfg.cores[a.core]], mk("step", a.mem, a.f, a.x, a.z)
		return &Next{src, x, func() ([]*H, string) { return s.runCore(a, src, x) }}
	case "ask":
		g := s.cfg.commands[a.by+"\n"+a.ask]
		if FAULT == "any-actor" && g == "" {
			for k, v := range s.cfg.commands {
				if strings.HasSuffix(k, "\n"+a.ask) {
					g = v
				}
			}
		}
		if a.asks <= 100 {
			if ps, ok := names(req.V, a.ask); ok && (a.ask == "read" || a.ask == "seen") {
				if a.ask == "seen" && FAULT != "seen-is-now" {
					past := st.at(st.idx[a.sceneState])
					return &Next{op("seen"), mk("then", a.scene, a.req), one(answerOf(func(p string) Held { return past[p] }, ps))}
				}
				return &Next{op(a.ask), mk(map[string]any{"read": "now", "seen": "then"}[a.ask], map[string]string{"read": now.name(), "seen": a.scene}[a.ask], a.req), one(answerOf(func(p string) Held { return st.places[p] }, ps))}
			}
			if m, ok := req.V.(M); ok && a.ask == "change" && len(m) == 1 {
				if f, ok := m["change"].(float64); ok && f == math.Trunc(f) {
					z := nothing
					if t, ok := s.acts[int(f)]; ok && s.coreOf[t] == st.name {
						z = s.handles[t]
					}
					return &Next{op("change"), mk("now", now.name(), a.req), one(z)}
				}
			}
		}
		x, z := mk(M{"actor": a.by, "asked": a.ask, "ask": a.asks}, s.config, a.req), mk(M{"denied": "not granted"})
		if a.asks > 100 {
			z = mk(M{"failed": "too many asks"})
		} else if g != "" {
			z = mk(M{"granted": a.ask}, g)
		}
		return &Next{op("authority"), x, one(z)}
	case "start":
		return &Next{s.handles[a.cmd], req, nil}
	case "edit":
		z, l := mk(M{"failed": "somebody else left what this would change"}), L{}
		if s.cfg.edits[a.by+"\n"+a.core] {
			for _, p := range s.others(a) {
				l = append(l, p)
			}
			z = mk(M{"granted": l})
		}
		return &Next{op("authority"), mk(M{"actor": a.by, "act": a.n, "edit": a.core}, s.config, now.name(), a.out), one(z)}
	case "put":
		return &Next{op("put"), mk(M{"act": a.n, "by": a.by}, append([]string{now.name(), a.out}, a.reads...)...), one(s.doPut(a, st, now.name()))}
	}
	return nil
}
func (s *Sup) took(a *Act, x X) {
	a.last = x.N
	f, z := s.handles[x.F], s.handles[x.Z]
	if z == nil {
		z = nothing
	}
	was := a.phase
	switch was {
	case "core":
		v, _ := z.V.(M)
		a.phase = "end"
		if t, ok := v["ask"].(string); ok && len(z.P) == 2 && v["failed"] == nil {
			a.phase, a.ask, a.mem, a.req = "ask", t, z.P[0], z.P[1]
			a.asks++
		} else if p, _ := v["put"].(M); len(p) > 0 {
			a.phase, a.out = "put", x.Z
			if len(s.others(a)) > 0 {
				a.phase = "edit"
			}
		}
	case "ask":
		a.phase, a.f, a.x, a.z = "core", x.F, x.X, x.Z
		m, _ := f.V.(M)
		if m["supervisor"] == "read" {
			a.reads = append(a.reads, x.Z)
			if FAULT == "one-read" {
				a.reads = a.reads[:1]
			}
		}
		if v, _ := z.V.(M); m["supervisor"] == "authority" {
			if v["failed"] != nil {
				a.phase = "end"
			} else if v["granted"] != nil && len(z.P) == 1 {
				a.phase, a.cmd = "start", z.P[0]
			}
		}
	case "start":
		a.phase = "running"
	case "edit":
		a.phase = "put"
		if v, _ := z.V.(M); v["failed"] != nil {
			a.phase = "end"
		}
	default:
		a.phase = "end"
	}
}
func (s *Sup) doPut(a *Act, c *Core, from string) *H {
	fail := func(w string) *H { return mk(M{"failed": w}) }
	last := map[string]Held{}
	for _, r := range a.reads {
		h := s.handles[r]
		v, _ := h.V.(M)
		for p, x := range v {
			last[p] = held(x, h.P)
		}
	}
	for p, h := range last {
		if c.places[p] != h && FAULT != "no-put-recheck" {
			return fail(p + " changed")
		}
	}
	to, ks := map[string]Held{}, M{}
	for raw, h := range s.wants(a) {
		name := strings.ReplaceAll(raw, "*", fmt.Sprint("#", a.n))
		_, known := c.places[name]
		if c := utf8.RuneCountInString(raw); c < 1 || c > 100 {
			return fail("the length of a name")
		}
		if !known && strings.Contains(raw, "#") && FAULT != "any-name" {
			return fail("# in a name")
		}
		if _, twice := to[name]; twice {
			return fail("a name twice")
		}
		if h.Act != a.n && h != (Held{}) && !c.held[heldKey(name, h)] && FAULT != "any-held" {
			return fail("it never held that")
		}
		to[name] = h
		ks[name] = true
	}
	l, put := &list{[]string{from}}, M{}
	for _, p := range keysOf(ks) {
		w := c.places[p]
		was := L{l.at(w.H), w.Act}
		put[p] = L{was, L{l.at(to[p].H), to[p].Act}}
	}
	return mk(M{"act": a.n, "by": a.by, "put": put}, l.p...)
}

// Goes on until the action ends or has started a command, and commits.
func (s *Sup) carry(e *Entry, a *Act, answer func(M)) {
	for {
		if FAULT == "partial-publish" {
			s.commit(e, true)
		}
		n := s.what(a)
		if n == nil {
			break
		}
		for _, p := range n.x.P {
			if s.handles[p] == nil {
				if p == nothing.name() {
					s.add(e, nothing)
				} else {
					s.state(e, a.core)
				}
			}
		}
		x := X{F: s.add(e, n.f), X: s.add(e, n.x), After: a.last}
		if n.z == nil {
			x.N = s.cross(e, x)
			s.took(a, x)
			s.commit(e, FAULT != "no-sync-before-command")
			s.command(a, answer)
			// The act may have been a report, and the state had moved on.
			e = s.begin(0)
			vs := s.follow(e)
			s.commit(e, true)
			s.send(vs)
			return
		}
		hs, _ := n.z()
		for _, h := range hs {
			x.Z = s.add(e, h)
		}
		x.N = s.cross(e, x)
		s.took(a, x)
	}
	vs := s.follow(e)
	s.commit(e, FAULT != "answer-before-sync")
	if FAULT == "view-first" {
		s.send(vs)
		vs = nil
	}
	answer(s.answer(a.id, a.n))
	if FAULT == "answer-before-sync" {
		s.sync()
	}
	s.send(vs)
}
func (s *Sup) command(a *Act, answer func(M)) {
	argv := []string{}
	for _, x := range s.handles[a.cmd].V.(M)["command"].(L) {
		argv = append(argv, str(x))
	}
	in := canon(s.handles[a.req].json())
	s.running++
	s.waiting[a.by]++
	work := func() *H { s.step(); z := runCommand(argv, in); s.step(); return z }
	then := func(z *H) {
		s.running--
		if FAULT != "stays-busy" {
			s.waiting[a.by]--
		}
		e := s.begin(0)
		n := s.add(e, z)
		start := a.last
		s.cross(e, X{Of: start, Z: n})
		a.phase, a.f, a.x, a.z = "core", s.xs[start-1].F, s.xs[start-1].X, n
		s.carry(e, a, answer)
	}
	if FAULT == "slow-blocks" {
		z := work()
		s.job(func() { then(z) })
		return
	}
	go func() { z := work(); s.job(func() { then(z) }) }()
}
func runCommand(argv []string, in string) *H {
	c := exec.Command(argv[0], argv[1:]...)
	var o, e bytes.Buffer
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(in), &o, &e
	err := c.Run()
	var ee *exec.ExitError
	if c.ProcessState == nil || errors.As(err, &ee) && ee.ExitCode() < 0 {
		return mk(M{"unrun": fmt.Sprint(err)})
	}
	v, jerr := parse(o.String())
	if jerr != nil {
		v = strings.ToValidUTF8(o.String(), "\uFFFD")
	}
	return mk(M{"exit": c.ProcessState.ExitCode(), "output": v, "stderr": strings.ToValidUTF8(e.String(), "\uFFFD")})
}

// The answer to act n, from the log.
func (s *Sup) answer(id string, n int) M {
	r := M{"id": id, "act": n}
	last := n
	var done any
	for {
		x := s.xs[last-1]
		if x.Z == "" && s.outs[last] == "" {
			r["unresolved"] = last
			return r
		}
		nx := s.next[last]
		if nx == 0 {
			break
		}
		if z := s.handles[s.xs[nx-1].Z]; z != nil {
			if v, ok := z.V.(M); ok && s.isCore(nx) {
				done = v["done"]
			}
		}
		last = nx
	}
	if m, _ := s.handles[s.xs[last-1].Z].V.(M); m["failed"] != nil {
		r["failed"] = m["failed"]
		return r
	}
	r["done"], r["state"] = done, nil
	if st, ok := s.acts[n]; ok {
		r["state"] = st
	}
	return r
}
func (s *Sup) isCore(n int) bool {
	m, _ := s.handles[s.xs[n-1].F].V.(M)
	return m["core"] != nil
}

// --- views
func (s *Sup) prepare(e *Entry, t *Sess, core, state string, follow bool, base int) *View {
	in := mk(M{"to": t.actor, "version": 1, "follow": follow}, state)
	if base > 0 {
		in.P = append(in.P, s.views[base].state)
	}
	n := s.cross(e, X{F: s.add(e, op("look")), X: s.add(e, in), Z: state, Session: t.name, Base: base})
	if follow {
		last := 0
		if f := t.follows[core]; f != nil {
			last = f.last
		}
		t.follows[core] = &Follow{n, last}
	}
	return s.views[n]
}

// The views that are due now.
func (s *Sup) follow(e *Entry) []*View {
	out := []*View{}
	for _, t := range s.order {
		if t.conn == nil || t.ended {
			continue
		}
		m := M{}
		for c := range t.follows {
			m[c] = true
		}
		for _, c := range keysOf(m) {
			f, now := t.follows[c], s.core(space(c)).now
			if (f.out == 0 || FAULT == "view-each-act") && f.last > 0 && s.views[f.last].state != now {
				out = append(out, s.prepare(e, t, c, now, true, f.last))
			}
		}
	}
	return out
}
func (s *Sup) send(vs []*View) {
	for _, v := range vs {
		s.sessions[v.sess].conn.push(s.say(v))
	}
}
func (s *Sup) report(v *View) {
	v.installed = true
	if t := s.sessions[v.sess]; t.conn != nil && t.follows[v.core] != nil && t.follows[v.core].out == v.n {
		t.follows[v.core] = &Follow{0, v.n}
	}
}
func (s *Sup) say(v *View) M {
	c := s.core(v.core)
	k, j := c.idx[v.state], 0
	pl, mine, hs := c.at(k), L{}, M{}
	if v.base > 0 {
		j = c.idx[s.views[v.base].state]
		pl = map[string]Held{}
		first := map[string]string{}
		for _, p := range c.hist[j:k] {
			for _, ch := range p.ch {
				if _, ok := first[ch.place]; !ok {
					first[ch.place] = ch.was.H
				}
				pl[ch.place] = ch.now
			}
		}
		for p, h := range first {
			if pl[p].H == h {
				delete(pl, p)
			}
		}
		if FAULT == "patch-forgets-empty" {
			for p, h := range pl {
				if h.H == "" {
					delete(pl, p)
				}
			}
		}
	}
	for _, p := range c.hist[j:k] {
		if p.by == v.to {
			mine = append(mine, p.act)
		}
	}
	if FAULT == "mine-forgets" && s.seq < 6 {
		mine = L{}
	}
	order := []string{}
	for p, h := range pl {
		if h.H != "" || v.base > 0 {
			order = append(order, p)
		}
	}
	sort.Slice(order, func(i, j int) bool {
		if FAULT == "order-forgets" && pl[order[i]].Act != pl[order[j]].Act {
			return pl[order[i]].Act < pl[order[j]].Act
		}
		return c.rank[order[i]] < c.rank[order[j]]
	})
	var walk func(n string)
	walk = func(n string) {
		if s.isState(n) || hs[n] != nil {
			return
		}
		h := s.handles[n]
		hs[n] = h.json()
		for _, p := range h.P {
			walk(p)
		}
	}
	ps := L{}
	for _, p := range order {
		if pl[p].H == "" {
			ps = append(ps, L{p, nil, c.rank[p]})
			continue
		}
		ps = append(ps, L{p, pl[p].H, c.rank[p]})
		walk(pl[p].H)
	}
	m := M{"view": v.n, "session": v.sess, "core": v.core, "state": v.state, "base": nil, "places": ps, "mine": mine, "handles": hs}
	if v.base > 0 {
		m["base"] = v.base
	}
	return m
}

// --- connections
type Conn struct {
	w      io.Writer
	mu     sync.Mutex
	cond   *sync.Cond
	queue  []string
	waits  int
	dead   bool
	actors map[string]bool
	sess   map[string]*Sess
	studio *Studio
	busy   bool
}

func (s *Sup) connect(w io.Writer) *Conn {
	c := &Conn{w: w, actors: map[string]bool{}, sess: map[string]*Sess{}}
	c.cond = sync.NewCond(&c.mu)
	s.conns = append(s.conns, c)
	go func() {
		for {
			c.mu.Lock()
			for len(c.queue) == 0 {
				c.busy = false
				c.cond.Broadcast()
				c.cond.Wait()
			}
			t := c.queue[0]
			c.queue = c.queue[1:]
			c.busy = true
			c.mu.Unlock()
			s.step()
			if _, e := io.WriteString(c.w, t+"\n"); e != nil {
				c.mu.Lock()
				c.dead = true
				c.mu.Unlock()
			}
			s.step()
			c.mu.Lock()
			c.waits--
			c.cond.Broadcast()
			c.mu.Unlock()
		}
	}()
	return c
}
func (c *Conn) push(m M) {
	t := canon(m)
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.dead {
		return
	}
	c.waits++
	c.queue = append(c.queue, t)
	c.cond.Broadcast()
}
func (c *Conn) flush(d time.Duration) {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		c.mu.Lock()
		idle := c.dead || len(c.queue) == 0 && c.waits <= 0
		c.mu.Unlock()
		if idle {
			return
		}
		time.Sleep(time.Millisecond)
	}
}
func (c *Conn) end() {
	for _, t := range c.sess {
		t.ended = true
	}
}

// One line, or only that it was too long.
func readLine(r *bufio.Reader) (string, bool, error) {
	var b []byte
	long := false
	for {
		p, e := r.ReadSlice('\n')
		if !long && len(b)+len(p) > maxLine+1 {
			long, b = true, nil
		}
		if !long {
			b = append(b, p...)
		}
		if e == bufio.ErrBufferFull {
			continue
		}
		return strings.TrimRight(string(b), "\r\n"), long, e
	}
}
func (s *Sup) listen(c *Conn, r io.Reader, ended func()) {
	in := bufio.NewReaderSize(r, 1<<16)
	for {
		c.mu.Lock()
		for c.waits >= 64 && !c.dead && FAULT != "reads-on" {
			c.cond.Wait()
		}
		c.mu.Unlock()
		l, long, e := readLine(in)
		if c.studio != nil && l != "" {
			c.studio.heard = time.Now()
			if c.studio.silent {
				s.job(func() { s.back(c.studio) })
			}
		}
		if long {
			c.push(M{"id": nil, "error": "the line is too long"})
		} else if strings.TrimSpace(l) != "" {
			s.take(c, l)
			if FAULT != "takes-ahead" {
				done := make(chan bool)
				s.job(func() { close(done) })
				<-done
			}
		}
		if e != nil {
			s.job(ended)
			return
		}
	}
}

// Parsed as it comes, done in turn.
func (s *Sup) take(c *Conn, line string) {
	v, err := parse(line)
	m, ok := v.(M)
	if err != nil || !ok || deep(v) > 10000 {
		var loose struct{ Id any }
		json.Unmarshal([]byte(line), &loose)
		if i := strings.Index(line, `"id":"`); FAULT == "guesses-id" && i >= 0 {
			loose.Id, _, _ = strings.Cut(line[i+6:], `"`)
		}
		if FAULT != "guesses-id" && deep(v) > 10000 {
			loose.Id = nil
		}
		if t, ok := loose.Id.(string); !ok || !utf8.ValidString(t) {
			loose.Id = nil
		}
		c.push(M{"id": loose.Id, "error": "not JSON with a canonical form"})
		return
	}
	if st := c.studio; st != nil && m["op"] == "pong" {
		if m["ping"] == float64(st.ping) {
			st.answered = st.ping
		}
		return
	}
	s.job(func() { s.handle(c, m) })
}
func (s *Sup) job(f func()) {
	s.jobMu.Lock()
	s.jobs = append(s.jobs, f)
	s.jobCond.Signal()
	s.jobMu.Unlock()
}
func size(v any, max int) (string, bool) {
	t, ok := v.(string)
	n := utf8.RuneCountInString(t)
	return t, ok && n >= 1 && n <= max
}

func (s *Sup) handle(c *Conn, m M) {
	bad := func(w string) { c.push(M{"id": m["id"], "error": w}) }
	if m["op"] == "installed" {
		t := c.sess[str(m["session"])]
		n, _ := m["view"].(float64)
		v := s.views[int(n)]
		if v == nil || t == nil || v.sess != t.name || v.installed {
			return
		}
		f := t.follows[v.core]
		out := f != nil && f.out == v.n
		s.report(v)
		s.pending = append(s.pending, v.n)
		if out && s.core(v.core).now != v.state || FAULT == "sync-each-report" {
			e := s.begin(0)
			vs := s.follow(e)
			s.commit(e, true)
			s.send(vs)
		}
		return
	}
	id, ok := size(m["id"], 200)
	if !ok {
		bad("id")
		return
	}
	by := str(m["by"])
	if t := s.sessions[str(m["session"])]; m["op"] == "look" && t != nil {
		by = t.actor
	}
	most := 64
	if FAULT == "busy-late" {
		most = 65
	}
	if s.waiting[by] >= most && FAULT != "never-busy" {
		bad("busy")
		return
	}
	switch m["op"] {
	case "stats":
		open := L{}
		for _, x := range s.xs {
			if x.Z == "" && s.outs[x.N] == "" {
				open = append(open, x.N)
			}
		}
		c.push(M{"id": id, "syncs": s.syncs, "bytes": float64(s.size), "entries": s.seq, "crossings": len(s.xs), "open": open})
	case "open":
		by, ok := size(m["by"], 100)
		if !ok || c.studio != nil {
			bad("not here, or not a name")
			return
		}
		e := s.begin(0)
		n := s.cross(e, X{F: s.add(e, op("session")), X: s.add(e, mk(M{"to": by}, s.config)), Z: s.add(e, mk(M{"actor": by}))})
		s.commit(e, true)
		t := s.sessions[fmt.Sprint("s", n)]
		t.conn, c.actors[by], c.sess[t.name] = c, true, t
		c.push(M{"id": id, "session": t.name, "actor": by, "log": s.identity})
	case "close":
		if c.studio == nil {
			bad("only Studio closes")
			return
		}
		c.push(M{"id": id, "closed": true})
		s.wanted(c.studio)
	case "look":
		s.look(c, id, m, bad)
	case "act":
		s.act(c, id, m, bad)
	default:
		bad("no such op")
	}
}
func (s *Sup) look(c *Conn, id string, m M, bad func(string)) {
	t, core := c.sess[str(m["session"])], str(m["core"])
	if t == nil || t.ended {
		bad("not a session of this connection")
		return
	}
	if _, ok := s.cfg.cores[core]; !ok && s.cores[core] == nil {
		bad("no such core")
		return
	}
	follow, isB := m["follow"].(bool)
	if f, has := m["follow"]; has && f != nil && !isB {
		bad("follow")
		return
	}
	e := &Entry{}
	st, asked := m["state"]
	if asked && st != nil {
		n := str(st)
		if follow || s.handles[n] == nil || !s.isState(n) || s.coreOf[n] != space(core) {
			bad("not a state of this core, or one that cannot be followed")
			return
		}
		e = s.begin(0)
	} else {
		e = s.begin(0)
		st = s.state(e, core)
	}
	v := s.prepare(e, t, core, str(st), follow, 0)
	s.commit(e, FAULT != "view-unsynced")
	r := s.say(v)
	r["id"] = id
	c.push(r)
}

// A handle that was sent, or why it is not one.
func (s *Sup) sent(v any, may bool) *H {
	m, _ := v.(M)
	val, has := m["value"]
	ps, has2 := m["parts"]
	if !has || !has2 && !may || deep(val) > 1000 {
		return nil
	}
	h := mk(val)
	if l, ok := ps.(L); ok {
		for _, p := range l {
			if s.handles[str(p)] == nil {
				return nil
			}
			h.P = append(h.P, str(p))
		}
	} else if has2 {
		return nil
	}
	return h
}
func (s *Sup) act(c *Conn, id string, m M, bad func(string)) {
	by, ok := size(m["by"], 100)
	core := str(m["core"])
	if !ok || !c.actors[by] {
		bad("this connection is not for that actor")
		return
	}
	made, scene := s.sent(m["made"], true), s.sent(m["scene"], false)
	if made == nil || scene == nil {
		bad("made or scene")
		return
	}
	actor := mk(M{"actor": by})
	dn, _ := m["delivery"].(float64)
	v := s.views[int(dn)]
	if n, ok := s.ids[id]; ok {
		x := s.xs[n-1]
		if FAULT != "id-reuse" && (x.F != actor.name() || x.X != scene.name() || x.Z != made.name() || x.Session != str(m["session"]) || float64(x.Delivery) != dn || v.core != space(core)) {
			bad("the id was used for something else")
			return
		}
		r := s.answer(id, n)
		if u := r["unresolved"]; u != nil && FAULT == "retry-reruns" {
			argv := []string{}
			for _, a := range s.handles[s.xs[u.(int)-1].F].V.(M)["command"].(L) {
				argv = append(argv, str(a))
			}
			go runCommand(argv, "{}")
		}
		c.push(r)
		return
	}
	if v == nil || s.cfg.cores[core] == "" || (v.sess != str(m["session"]) || v.to != by) && FAULT != "any-view" || v.core != space(core) || len(scene.P) != 1 || scene.P[0] != v.state && FAULT != "any-scene" {
		bad("not a view that was prepared for this")
		return
	}
	sv, _ := scene.V.(M)
	in, _ := sv["scene"].(M)
	_, h1 := in["view"]
	_, h2 := in["brush"]
	pend, h3 := sv["pending"].(L)
	if len(sv) != 2 || len(in) != 2 || !h1 || !h2 || !h3 {
		bad("the form of a scene")
		return
	}
	seen := map[string]bool{id: true}
	for _, p := range pend {
		t, ok := p.(string)
		if !ok || seen[t] {
			bad("pending")
			return
		}
		seen[t] = true
		if n, ok := s.ids[t]; ok && (s.actor(n) != by || s.views[s.xs[n-1].Delivery].core != v.core) {
			bad("pending names an act of somebody else")
			return
		}
	}
	e := s.begin(v.n)
	a := &Act{by: by, core: core, id: id, sess: v.sess, phase: "core", sceneState: v.state}
	a.f, a.x, a.z = s.add(e, actor), s.add(e, scene), s.add(e, made)
	a.scene, a.mem = a.x, nothing.name()
	s.report(v)
	a.n = s.cross(e, X{F: a.f, X: a.x, Z: a.z, ID: id, Session: v.sess, Delivery: v.n})
	a.last = a.n
	s.carry(e, a, c.push)
}

// --- the whole
func (s *Sup) run() {
	for {
		s.jobMu.Lock()
		for len(s.jobs) == 0 && !(s.ending && s.running == 0) {
			s.jobCond.Wait()
		}
		if len(s.jobs) == 0 {
			s.jobMu.Unlock()
			break
		}
		f := s.jobs[0]
		s.jobs = s.jobs[1:]
		s.jobMu.Unlock()
		f()
	}
	e := s.begin(0)
	s.commit(e, true)
	for _, c := range s.conns {
		c.flush(time.Second)
	}
	s.w.kill()
	os.Exit(s.code)
}
func main() {
	if len(os.Args) == 3 && os.Args[1] == "worker" {
		FAULT = os.Args[2]
		work()
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "verify" {
		verify(os.Args[2])
		return
	}
	if len(os.Args) == 3 && os.Args[1] == "index" {
		index(os.Args[2])
		return
	}
	s := newSup()
	sources := map[string]string{"canvas": canvasSrc, "outbox": outboxSrc}
	coresDir, grantsFile, actor := "", "", "human"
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
		case "-actor":
			actor = next()
		case "-crash-at":
			fmt.Sscan(next(), &s.crash)
		case "-lose-unsynced":
			s.lose = true
		case "-studio":
			s.studio = os.Args[i+1:]
			i = len(os.Args)
		default:
			fatal(errors.New("unknown flag"))
		}
	}
	if _, ok := size(actor, 100); s.path == "" || !ok || s.studio != nil && len(s.studio) == 0 {
		fatal(errors.New("-log is needed, and what -studio names"))
	}
	fault := func(name, from, to string) {
		if FAULT == name {
			if !strings.Contains(sources["canvas"], from) {
				fatal(errors.New("this fault is not in the canvas"))
			}
			sources["canvas"] = strings.Replace(sources["canvas"], from, to, 1)
		}
	}
	fault("undo-any", `if s == None or s["by"] != mem["by"]:`, `if s == None:`)
	fault("undo-left", `if here != left or act != now[1]:`, `if here != left:`)
	fault("no-race", `if i == None or z["parts"][i] != named[k]: # RACE`, `if False:`)
	fault("no-race", `held.append(z["parts"][i])`, `held.append(named[k])`)
	fault("no-seen", `if i == None or z["parts"][i] != named[k]: # SEEN`, `if False:`)
	if coresDir != "" {
		fs, _ := filepath.Glob(filepath.Join(coresDir, "*.star"))
		for _, f := range fs {
			b, e := os.ReadFile(f)
			if e != nil {
				fatal(e)
			}
			sources[strings.TrimSuffix(filepath.Base(f), ".star")] = string(b)
		}
	}
	grants := []grant{}
	if grantsFile != "" {
		b, e := os.ReadFile(grantsFile)
		if e == nil {
			e = json.Unmarshal(b, &grants)
		}
		if e != nil {
			fatal(e)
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
	good, seq, err := load(b, func(m M) error { return s.taken(m, s.apply) })
	if err != nil && FAULT != "opens-damage" {
		fatal(err)
	}
	for _, x := range s.xs { // what was reported before
		if x.Delivery > 0 {
			s.views[x.Delivery].installed = true
		}
	}
	// The configuration: what was read at this start.
	conf, ps := M{"actor": actor, "studio": nil}, &list{[]string{}}
	e := &Entry{}
	cmds, edits, twice := L{}, L{}, map[string]bool{}
	for _, g := range grants {
		if g.Edit != "" {
			edits = append(edits, L{g.Actor, g.Edit})
			continue
		}
		if g.Name == "read" || g.Name == "seen" || g.Name == "change" || g.Name == "" || len(g.Command) == 0 || twice[g.Actor+"\n"+g.Name] {
			fatal(errors.New("a bad grant"))
		}
		twice[g.Actor+"\n"+g.Name] = true
		argv := L{}
		for _, a := range g.Command {
			argv = append(argv, a)
		}
		cmds = append(cmds, L{g.Actor, ps.at(s.add(e, mk(M{"command": argv, "name": g.Name})))})
	}
	cs, all := M{}, M{}
	for k := range sources {
		all[k] = true
	}
	for _, k := range keysOf(all) {
		cs[k] = ps.at(s.add(e, mk(M{"core": k, "source": sources[k]})))
	}
	if s.studio != nil {
		argv := L{}
		for _, a := range s.studio {
			argv = append(argv, a)
		}
		conf["studio"] = ps.at(s.add(e, mk(M{"studio": argv})))
	}
	if s.identity == "" || FAULT == "new-identity" {
		r := make([]byte, 16)
		rand.Read(r)
		s.identity = hex.EncodeToString(r)
	}
	conf["cores"], conf["commands"], conf["edits"], conf["log"] = cs, cmds, edits, s.identity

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
		s.write("skai3-log-v2\n")
	}
	s.cross(e, X{F: s.add(e, op("boot")), X: s.add(e, nothing), Z: s.add(e, mk(conf, ps.p...))})
	s.commit(e, true)

	in := s.connect(os.Stdout)
	go s.listen(in, os.Stdin, func() {
		in.end()
		if s.studio == nil {
			s.ending = true
		}
	})
	if s.studio != nil {
		s.job(s.startStudio)
	}
	s.run()
}
