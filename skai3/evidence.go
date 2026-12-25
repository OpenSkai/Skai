package main

import (
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The current Studio supervisor runs one actor on one core per boot. Opening an
// old drawing rebuilds these bindings without consulting today's embedded core.
type evidence struct {
	policy                               *policy
	core                                 string
	worker                               workerBinding
	isolated, scenes                     bool
	drawing, boot, actor, source, active string
	boots                                map[string]bool
	sessions                             map[string]*binding
}
type binding struct {
	boot, actor, core string
	launch, pid       int
	exited            bool
	targets           []string
	reported          map[int]bool
}

func newEvidence() *evidence {
	return &evidence{boots: map[string]bool{}, sessions: map[string]*binding{}}
}
func (v *evidence) live(session string) *binding {
	b := v.sessions[session]
	if b == nil || b.boot != v.boot || b.actor != v.actor || session != v.active || b.exited || b.pid <= 0 {
		return nil
	}
	return b
}
func (b *binding) matches(delivery int, target string) bool {
	return b != nil && delivery > 0 && delivery <= len(b.targets) && b.targets[delivery-1] == target
}

// The launcher records the Unix ProcessState text after the PID. Signal
// descriptions vary by platform, so check their shape without resolving them
// against the verifying host's signal table.
var signalExit = regexp.MustCompile(`^signal: [A-Za-z][A-Za-z0-9 /()-]*[A-Za-z0-9)]$`)

func (b *binding) validExit(detail string) bool {
	state, ok := strings.CutPrefix(detail, fmt.Sprintf("pid=%d ", b.pid))
	if !ok {
		return false
	}
	if code, ok := strings.CutPrefix(state, "exit status "); ok {
		n, err := strconv.ParseUint(code, 10, 8)
		return err == nil && code == strconv.FormatUint(n, 10)
	}
	return signalExit.MatchString(state)
}

func oldBootRecord(drawing, boot, by, source string) object {
	return object{"kind": "boot", "drawing": drawing, "boot": boot, "grants": object{by: list{"canvas"}}, "commands": object{}, "sources": object{"canvas": source}, "limits": object{"asks": num(maxAsks), "actBytes": num(1 << 20)}, "projection": num(1)}
}
func bootRecord(drawing, boot, by, source string) object {
	r := oldBootRecord(drawing, boot, by, source)
	limits := r["limits"].(object)
	limits["workerBytes"] = num(workerFrameLimit)
	limits["workerRSS"] = num(workerRSSLimit)
	limits["workerSteps"] = num(maxSteps)
	limits["actionMS"] = num(int(actionLimit / time.Millisecond))
	return r
}
func (v *evidence) sessionRecord(id string) object {
	return object{"kind": "session", "session": id, "boot": v.boot, "actor": v.actor, "core": v.core}
}
func (v *evidence) preparation() object {
	return object{"kind": "prepared", "session": v.active, "actor": v.actor, "core": v.core, "delivery": num(1 + len(v.sessions[v.active].targets)), "base": nil, "projection": num(1)}
}
func stringAt(o object, key string) string { s, _ := o[key].(string); return s }

func (l *Log) beginEntry(e *Entry) error {
	if e.Records == nil {
		return nil
	}
	if l.v2 == nil {
		l.v2 = newEvidence()
	}
	for i, r := range e.Records {
		switch r["kind"] {
		case "prepared":
			if i != len(e.Records)-1 || len(e.Crossings) == 0 {
				return errors.New("misplaced preparation")
			}
			continue
		case "session":
			if l.v2.policy != nil {
				if len(e.Records) != 1 || len(e.Crossings) != 1 || !l.v2.policy.access || e.Crossings[0].F != authority.Name || e.Crossings[0].After != 0 || e.Crossings[0].X != l.v2.sessionInput(stringAt(r, "session")).Name {
					return errors.New("session without authorization")
				}
				continue // apply after checking the authority crossing
			}
			fallthrough
		case "boot":
			if len(e.Records) != 1 || len(e.Crossings) != 0 {
				return errors.New("boot or session must stand alone")
			}
		case "observation", "worker exit":
			if len(e.Crossings) != 0 {
				return errors.New("unexpected crossing on observation")
			}
		}
		if err := l.fact(r); err != nil {
			return err
		}
	}
	if l.v2.boot == "" {
		return errors.New("missing boot")
	}
	for i, c := range e.Crossings {
		if i > 0 {
			prev := e.Crossings[i-1]
			after := prev.N
			if prev.Of != 0 {
				after = prev.Of
			}
			if c.After != after || prev.Z == "" {
				return errors.New("unrelated crossing")
			}
		}
		if i == 0 && c.After != 0 {
			return errors.New("unexpected continuation")
		}
	}
	return nil
}

func (l *Log) finishEntry(e *Entry) error {
	if l.v2 == nil || len(e.Crossings) == 0 {
		return nil
	}
	first, last := e.Crossings[0], e.Crossings[len(e.Crossings)-1]
	if l.v2.policy != nil && first.F == authority.Name && first.After == 0 {
		if len(e.Crossings) != 1 {
			return errors.New("unexpected continuation of session authority")
		}
		if l.v2.policy.access {
			if len(e.Records) != 1 || e.Records[0]["kind"] != "session" {
				return errors.New("missing authorized session")
			}
			return l.fact(e.Records[0])
		}
		if len(e.Records) != 0 {
			return errors.New("session after denial")
		}
		return nil
	}
	if err := l.ends(last); err != nil {
		return err
	}
	if n := len(e.Records); n > 0 && e.Records[n-1]["kind"] == "prepared" {
		if first.F != look.Name && first.ID == "" && (first.Of == 0 || kind(l.handles[l.at(first.Of).F]) != "command") {
			return errors.New("preparation without look or act")
		}
		return l.fact(e.Records[n-1])
	}
	if first.F == look.Name {
		return errors.New("look without preparation")
	}
	return nil
}

func (l *Log) fact(r object) error {
	v := l.v2
	session := stringAt(r, "session")
	b := v.live(session)
	delivery, _ := whole(r["delivery"])
	switch r["kind"] {
	case "worker exit":
		return v.takeExit(r)
	case "boot":
		drawing, boot := stringAt(r, "drawing"), stringAt(r, "boot")
		if drawing == "" || v.drawing != "" && v.drawing != drawing || boot == "" || v.boots[boot] {
			return errors.New("inconsistent boot")
		}
		by, core := stringAt(r, "actor"), stringAt(r, "core")
		sources, _ := r["sources"].(object)
		var p *policy
		isolated := true
		if _, configured := r["explicit"]; configured {
			var err error
			p, err = l.resolvePolicy(r, by, core)
			if err != nil {
				return err
			}
		} else {
			// Earlier v2 files have only a single canvas grant and no commands.
			grants, _ := r["grants"].(object)
			if v.policy != nil || len(grants) != 1 {
				return errors.New("invalid legacy boot")
			}
			by, core = keys(grants)[0], "canvas"
			source := stringAt(sources, core)
			h := l.handles[source]
			isolated = reflect.DeepEqual(r, bootRecord(drawing, boot, by, source))
			if !validActor(by) || h == nil || h.Name != handle(object{"core": core, "source": h.str("source")}).Name || !isolated && !reflect.DeepEqual(r, oldBootRecord(drawing, boot, by, source)) {
				return errors.New("unsupported boot configuration")
			}
		}
		v.scenes = r["scenes"] != nil
		v.worker = workerBinding{}
		v.policy, v.core, v.isolated = p, core, isolated
		v.drawing, v.boot, v.actor, v.source, v.active = drawing, boot, by, stringAt(sources, core), ""
		v.boots[boot] = true
	case "session":
		if v.boot == "" || session == "" || v.sessions[session] != nil || !reflect.DeepEqual(r, v.sessionRecord(session)) {
			return errors.New("invalid session binding")
		}
		if prev := v.sessions[v.active]; prev != nil && !prev.exited && (prev.launch == 0 || l.result[prev.launch] == 0 || prev.pid > 0) {
			return errors.New("previous launch unresolved or alive")
		}
		v.active = session
		v.sessions[session] = &binding{boot: v.boot, actor: v.actor, core: v.core, reported: map[int]bool{}}
	case "prepared":
		if b == nil || l.places[v.core] == nil {
			return errors.New("no live session")
		}
		want := v.preparation()
		target := l.places[v.core].now().name()
		want["target"] = target
		if !reflect.DeepEqual(r, want) {
			return errors.New("invalid preparation")
		}
		b.targets = append(b.targets, target)
	case "installed":
		if b == nil || !has(r, "kind", "session", "delivery") || delivery < 1 || delivery > len(b.targets) {
			return errors.New("unknown installation")
		}
		b.reported[delivery] = true
	case "observation":
		if b == nil || !has(r, "kind", "event", "session", "launch", "detail", "boot") || r["launch"] != num(b.launch) || r["boot"] != v.boot {
			return errors.New("invalid observation")
		}
		detail := stringAt(r, "detail")
		if detail == "" {
			return errors.New("missing observation detail")
		}
		switch r["event"] {
		case "exit":
			if !b.validExit(detail) {
				return errors.New("invalid exit observation")
			}
			b.exited = true
		case "stall":
			delivery := len(b.targets)
			if delivery == 0 || b.reported[delivery] || detail != fmt.Sprintf("delivery %d", delivery) {
				return errors.New("invalid stalled delivery")
			}
		case "disconnect", "heartbeat-failure", "recovery", "close":
		default:
			return errors.New("unknown observation")
		}
	default:
		return fmt.Errorf("unknown record %v", r["kind"])
	}
	return nil
}

var launchStudio = handle(object{"supervisor": "launch"})
var signalStudio = handle(object{"supervisor": "termination"})

func isProcess(name string) bool {
	return workerOperation(name) || name == launchStudio.Name || name == signalStudio.Name
}

func (l *Log) validateCrossing(c Crossing) error {
	v := l.v2
	f, x := l.handles[c.F], l.handles[c.X]
	if f != nil && kind(f) == "actor" {
		if err := l.validateAct(c, x, l.handles[c.Z]); err != nil {
			return err
		}
		v.sessions[c.Session].reported[c.Delivery] = true
		return nil
	}
	if c.Session != "" || c.Receiving != "" || c.Delivery != 0 || c.ID != "" || c.Dependencies != nil || c.OmittedParts {
		return errors.New("act fields on another crossing")
	}
	if workerOperation(c.F) || c.Of != 0 && workerOperation(l.at(c.Of).F) {
		return l.workerCrossing(c)
	}
	if c.Of != 0 {
		start := l.at(c.Of)
		if kind(l.handles[start.F]) == "command" {
			if v.policy == nil || start.After == 0 || l.handles[l.at(start.After).X].str("boot") != v.boot {
				return errors.New("command outside governing boot")
			}
			return nil
		}
		if !isProcess(start.F) || l.result[c.Of] != 0 {
			return errors.New("unmatched process outcome")
		}
		input := l.handles[start.X]
		session := input.str("session")
		b := v.sessions[session]
		z := l.handles[c.Z]
		o, _ := z.Value.(object)
		if b == nil || session != v.active || b.boot != v.boot || len(z.Parts) != 0 {
			return errors.New("invalid process outcome")
		}
		if has(o, "failure") && z.str("failure") != "" {
			return nil
		}
		if start.F == launchStudio.Name {
			pid, _ := whole(o["pid"])
			if !has(o, "pid") || pid <= 0 {
				return errors.New("invalid launch outcome")
			}
			b.pid = pid
		} else if !has(o, "accepted") || o["accepted"] != true {
			return errors.New("invalid signal outcome")
		}
		return nil
	}
	if isProcess(c.F) {
		b := v.sessions[v.active]
		if b == nil || x.str("session") != v.active || x.str("boot") != v.boot || c.After != 0 || c.Z != "" || len(x.Parts) != 0 {
			return errors.New("unbound process operation")
		}
		o, _ := x.Value.(object)
		if c.F == launchStudio.Name {
			if b.launch != 0 || !has(o, "boot", "session", "path", "pipes") || x.str("path") == "" || !reflect.DeepEqual(o["pipes"], list{num(3), num(4)}) {
				return errors.New("invalid launch intent")
			}
			b.launch = c.N
		} else if v.live(v.active) == nil || !has(o, "boot", "session", "signal", "launch", "pid") || x.str("signal") == "" || o["launch"] != num(b.launch) || o["pid"] != num(b.pid) {
			return errors.New("invalid signal intent")
		}
		return nil
	}
	switch kind(f) {
	case "look":
		if v.live(v.active) == nil || x.str("to") != v.actor || len(x.Parts) != 1 || x.Parts[0] != c.Z {
			return errors.New("look outside session")
		}
		target := firstState(v.core).Name
		if p := l.places[v.core]; p != nil {
			target = p.now().name()
		}
		if target != c.Z {
			return errors.New("unexpected look state")
		}
	case "core":
		if v.isolated && (v.worker.pid <= 0 || v.worker.stopped != 0 || v.worker.kill != 0) {
			return errors.New("no live worker")
		}
		if stopped, _ := l.stopped(c); stopped {
			v.worker.stopped = c.N
		}
		if c.F != v.source {
			return errors.New("unexpected boot source")
		}
	case "seen", "read":
		expected, err := l.read(x, kind(f))
		if err != nil || expected.Name != c.Z {
			return errors.New("place answer disagrees with its state")
		}
	case "put":
		// Reconstruct the state from the committed core output. This runs no
		// program and protects history references before any full look is built.
		expected, err := l.put(x)
		if err != nil || expected.Name != c.Z {
			return errors.New("put result disagrees with recorded changes")
		}
	case "command":
		if v.policy == nil || c.After == 0 || l.at(c.After).F != authority.Name || !v.policy.allowed[f.str("name")] || v.policy.commands[f.str("name")].Name != c.F {
			return errors.New("unbound command")
		}
	}
	return nil
}
