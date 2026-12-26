package main

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
)

// client is an actor on one connection that follows two cores.
type client struct {
	*peer
	by   string
	has  map[string]view // the last view it was sent of each core
	told map[string]bool // whether that was reported
}

// Requests are sent without waiting, on two connections, while commands run. Afterwards every
// line that came is held against the log: which acts are in a state is read off the state itself.
func TestAnswersBeforeViews(t *testing.T) {
	for seed := range int64(4) {
		t.Run(fmt.Sprint(seed), func(t *testing.T) {
			grants := editors()
			for _, by := range []string{"human", "ai"} {
				grants = append(grants, object{"actor": by, "name": "post", "command": []string{"/bin/cat"}})
			}
			w := withStudioNotStarted(t, fmt.Sprintf("answers-before-views-%d", seed), "-grants", grantsFile(t, grants...))
			w.fail = "nosync:"
			w.start()
			w.quiet = true
			studio := w.studio()
			host := w.peer
			from := map[string]*peer{studio.session(): studio} // the connection of each session
			clients := []*client{{peer: studio, by: "human"}}
			for _, by := range []string{"ai", "human", "third"} {
				from[w.session(by)] = host
				clients = append(clients, &client{peer: host, by: by})
			}
			for _, c := range clients {
				c.has, c.told = map[string]view{}, map[string]bool{}
				session := studio.session()
				if c.peer == host {
					session = w.session(c.by)
				}
				for _, core := range []string{"canvas", "outbox"} {
					c.has[core] = c.looks(object{"session": session, "core": core, "follow": true})
				}
			}
			r := rand.New(rand.NewSource(seed))
			owed := map[*peer]int{}
			var sent []object
			settle := func() {
				t.Helper()
				for _, p := range []*peer{studio, host} {
					for ; owed[p] > 0; owed[p]-- {
						if a := p.next(); a == nil || a["error"] != nil {
							t.Fatalf("%v: %s", a, w.stderr)
						}
					}
					for _, v := range p.views {
						for _, c := range clients {
							if c.has[v.Core].Session == v.Session {
								c.has[v.Core], c.told[v.Core] = v, false
							}
						}
					}
					p.views = nil
				}
			}
			const steps = 600
			for range steps {
				c := clients[r.Intn(len(clients))]
				core := []string{"canvas", "canvas", "outbox"}[r.Intn(3)]
				v := c.has[core]
				acts := func(value any, parts ...string) {
					q := act(c.by, v, value, parts...)
					c.ask(q)
					owed[c.peer]++
					sent = append(sent, q)
					c.told[core] = true // an act is a report
				}
				switch k := r.Intn(10); {
				case k < 5 && core == "outbox":
					acts(object{"send": float64(r.Intn(9)), "to": "post"})
				case k < 4:
					acts(stroke(1, 1, 2, float64(r.Intn(9))))
				case k < 5 && len(v.Places) > 0:
					if p := v.Places[r.Intn(len(v.Places))]; p.handle != "" { // a patch says what is empty now
						acts(erase(p.place), p.handle)
					}
				case k < 7 && !c.told[core]:
					c.reports(v)
					c.told[core] = true
				case k == 7:
					c.ask(object{"op": "look", "session": v.Session, "core": core})
					owed[c.peer]++
				case k == 8 && len(sent) > 0: // on whichever connection, and perhaps while it runs
					q := sent[r.Intn(len(sent))]
					first, p := from[q["session"].(string)], []*peer{studio, host}[r.Intn(2)]
					if p == studio && q["by"] != "human" || p != first && owed[first] > 0 {
						break // that actor is not there, or it could come before the first
					}
					p.ask(with(q, nil))
					owed[p]++
				}
				if r.Intn(8) == 0 {
					settle()
				}
			}
			settle()
			studio.do(object{"op": "close"})
			studio.raw("!exit 0")
			for host.line() != nil {
			}
			same(t, "how it ended", w.ends(), 0)

			l := logOf(t, w.data())
			views, patches, checked, wrong := 0, 0, 0, list{}
			for _, p := range []*peer{studio, host} {
				answered := map[string]bool{}
				for i, a := range p.heard {
					if a["act"] != nil && a["unresolved"] == nil {
						answered[a["id"].(string)] = true
					}
					if a["view"] == nil {
						continue
					}
					views++
					if a["base"] != nil {
						patches++
					}
					for h := l.handles[a["state"].(string)]; h.field("act") != nil; h = l.handles[h.Parts[0]] {
						n, _ := whole(h.field("act"))
						c := l.at(n)
						if from[c.Session] != p {
							continue
						}
						checked++
						if !answered[c.ID] {
							wrong = append(wrong, object{"line": i, "view": a["view"], "act": n, "id": c.ID, "studio": p == studio})
						}
					}
				}
			}
			commands := strings.Count(string(w.data()), `"of":`)
			w.quiet = false
			w.wrote("two connections that do not wait, against the states in the log", object{"seed": seed, "steps": steps},
				object{"views": views, "patches": patches, "commands": commands, "acts in views": checked, "views before an answer": wrong})
			if len(wrong) > 0 {
				t.Fatalf("%d, the first of them %v", len(wrong), wrong[0])
			}
			if patches < 50 || commands < 30 || checked < 1000 {
				t.Fatalf("this tried too little: %d patches, %d commands, %d acts", patches, commands, checked)
			}
			w.verifies()
		})
	}
}
