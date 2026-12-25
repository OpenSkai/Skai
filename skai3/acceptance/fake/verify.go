package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"strings"
)

var errHeader = errors.New("not a skai3 log of this version")

func load(b []byte, each func(M) error) (good int, seq int, err error) {
	for n := 0; ; n++ {
		i := bytes.IndexByte(b[good:], '\n')
		if i < 0 {
			return good, seq, nil
		}
		l := string(b[good : good+i])
		if n == 0 {
			if l != "skai3-log-v2" {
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
func (s *Sup) taken(m M, cb func(X) error) error {
	for _, h := range m["handles"].(L) {
		o := h.(M)
		n := mk(o["value"])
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
		x := X{N: num2int(o["n"]), F: str(o["f"]), X: str(o["x"]), Z: str(o["z"]), After: num2int(o["after"]), Of: num2int(o["of"]), ID: str(o["id"]), Session: str(o["session"]), Delivery: num2int(o["delivery"]), Base: num2int(o["base"])}
		if x.N != len(s.xs)+1 {
			return errors.New("crossings do not count up")
		}
		for _, h := range []string{x.F, x.X, x.Z} {
			if h != "" && s.handles[h] == nil {
				return errors.New("a crossing of something not recorded")
			}
		}
		if x.Delivery > 0 && s.views[x.Delivery] == nil {
			return errors.New("a view that was never prepared")
		}
		if e := cb(x); e != nil {
			return e
		}
	}
	return nil
}
func (s *Sup) open() L {
	open := L{}
	for _, x := range s.xs {
		if x.Z == "" && s.outs[x.N] == "" {
			open = append(open, x.N)
		}
	}
	return open
}

func verify(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		fatal(err)
	}
	s := newSup()
	owner := map[int]*Act{}
	checked, differ, broken, stopped, vague := 0, 0, 0, 0, 0
	say := func(m M) { fmt.Println(canon(m)) }
	_, _, err = load(b, func(m M) error {
		var last *Act
		e := s.taken(m, func(x X) error {
			brk := func(ok bool, w string) {
				if !ok && FAULT != "verify-blind" {
					broken++
					say(M{"n": x.N, "broken": w})
				}
			}
			again := func(z string) {
				checked++
				if z != x.Z && FAULT != "verify-blind" {
					differ++
					say(M{"n": x.N, "recorded": x.Z, "again": z})
				}
			}
			if x.Of > 0 {
				if a := owner[x.Of]; a != nil {
					st := s.xs[x.Of-1]
					a.phase, a.f, a.x, a.z = "core", st.F, st.X, x.Z
					last = a
				}
				return s.apply(x)
			}
			f, _ := s.handles[x.F].V.(M)
			in, z := s.handles[x.X], s.handles[x.Z]
			v, _ := in.V.(M)
			view := s.views[x.Delivery]
			switch {
			case x.ID != "":
				t := s.sessions[x.Session]
				brk(view != nil && t != nil && t.actor == str(f["actor"]) && view.sess == x.Session && view.to == str(f["actor"]) && len(in.P) == 1 && in.P[0] == view.state, "an act of a view that was not prepared for it")
				if view == nil {
					return errors.New("no view")
				}
				view.installed = true
				a := &Act{n: x.N, last: x.N, by: str(f["actor"]), core: view.core, mem: nothing.name(), f: x.F, x: x.X, z: x.Z, scene: x.X, sceneState: view.state, phase: "core", id: x.ID}
				owner[x.N], last = a, a
			case f["page"] != nil:
				brk(view != nil && view.sess == x.Session && view.x == x.X && view.state == x.Z && view.to == f["page"], "a report of a view that was not prepared for it")
				if view != nil {
					view.installed = true
				}
			case f["supervisor"] == "look":
				t := s.sessions[x.Session]
				brk(t != nil && t.actor == v["to"], "a session of another actor")
				if x.Base > 0 {
					bv := s.views[x.Base]
					brk(bv != nil && bv.installed && bv.follow && bv.sess == x.Session && len(in.P) == 2 && in.P[1] == bv.state, "continues a view that was not installed")
				}
				again(in.P[0])
			case f["supervisor"] == "session":
				brk(len(in.P) == 1 && in.P[0] == s.config, "another configuration")
				again(mk(M{"actor": v["to"]}).name())
			case x.After > 0:
				a := owner[x.After]
				if a == nil {
					brk(false, "follows from nothing")
					break
				}
				brk(a.last == x.After, "follows from another crossing")
				owner[x.N], last = a, a
				n := s.what(a)
				if n == nil || a.phase == "running" {
					brk(false, "the action had ended")
					break
				}
				brk(n.f.name() == x.F && n.x.name() == x.X && (n.z == nil) == (x.Z == ""), "not what follows from what is before it: "+a.phase)
				if n.z != nil && z != nil {
					zv, _ := z.V.(M)
					if a.phase == "core" {
						n = &Next{s.handles[x.F], in, func() ([]*H, string) { return s.runCore(a, s.handles[x.F], in) }}
						if zv["stopped"] != nil {
							stopped++
							n = nil
						}
						if n != nil && f["core"] == nil {
							n = nil
						}
					}
					if n != nil {
						hs, why := n.z()
						if why != "" {
							vague++
							say(M{"n": x.N, "inconclusive": why})
						} else {
							for _, h := range hs {
								if s.handles[h.name()] == nil {
									s.handles[h.name()] = h
								}
							}
							again(hs[len(hs)-1].name())
						}
					}
				}
				if e := s.apply(x); e != nil {
					return e
				}
				s.took(a, x)
				return nil
			}
			return s.apply(x)
		})
		if e == nil && last != nil && last.phase != "end" && last.phase != "running" {
			broken++
			say(M{"n": last.last, "broken": "the action does not go on"})
			last.phase = "end"
		}
		return e
	})
	s.w.kill()
	if err != nil {
		fatal(err)
	}
	say(M{"checked": checked, "differ": differ, "broken": broken, "stopped": stopped, "inconclusive": vague, "open": s.open()})
	if differ+broken > 0 {
		os.Exit(1)
	}
	if vague > 0 {
		os.Exit(2)
	}
}
func index(path string) {
	b, err := os.ReadFile(path)
	if err != nil {
		fatal(err)
	}
	s := newSup()
	if _, _, err = load(b, func(m M) error { return s.taken(m, s.apply) }); err != nil {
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
