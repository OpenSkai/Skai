package main

import (
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"unicode/utf8"
)

// A supervisor launches a single actor and core this boot. Keep the complete
// policy in the log, but only resolve capabilities for that pair.
type policy struct {
	explicit, access, edit bool
	commands               map[string]*Handle
	allowed                map[string]bool
}

func validActor(by string) bool { return by != "" && length(by) <= 100 && utf8.ValidString(by) }

func configuration(by, core, file string, cores map[string]*Handle) (object, map[string]*Handle, error) {
	if !validActor(by) || core == "" || cores[core] == nil {
		return nil, nil, errors.New("invalid actor or unknown core")
	}
	grants := object{by: object{core: object{}}}
	bindings := map[string]*Handle{}
	if file != "" {
		data, err := os.ReadFile(file)
		if err != nil {
			return nil, nil, err
		}
		value, err := decodeAct(data)
		if err != nil {
			return nil, nil, err
		}
		o, _ := value.(object)
		grants, _ = o["grants"].(object)
		commands, _ := o["commands"].(object)
		if !has(o, "grants", "commands") || grants == nil || commands == nil {
			return nil, nil, errors.New("expected grants and commands objects")
		}
		for name, v := range commands {
			argv, ok := names(v)
			if !ok {
				return nil, nil, fmt.Errorf("invalid binding %q", name)
			}
			h, err := commandHandle(name, argv)
			if err != nil {
				return nil, nil, err
			}
			bindings[name] = h
		}
	}
	return grants, bindings, nil
}

func configuredBoot(drawing, boot, by, core string, explicit bool, grants, commands, sources object) object {
	r := bootRecord(drawing, boot, by, "")
	r["scenes"] = num(1)
	r["actor"], r["core"], r["explicit"] = by, core, explicit
	r["grants"], r["commands"], r["sources"] = grants, commands, sources
	return r
}

func (l *Log) resolvePolicy(r object, by, core string) (*policy, error) {
	grants, _ := r["grants"].(object)
	commands, _ := r["commands"].(object)
	sources, _ := r["sources"].(object)
	explicit, _ := r["explicit"].(bool)
	want := configuredBoot(stringAt(r, "drawing"), stringAt(r, "boot"), by, core, explicit, grants, commands, sources)
	if _, marked := r["scenes"]; !marked && !l.v2.scenes {
		delete(want, "scenes") // preserve earlier v2 boots, never downgrade
	}
	if !reflect.DeepEqual(want, r) || !validActor(by) || grants == nil || commands == nil || sources[core] == nil {
		return nil, errors.New("unsupported boot policy")
	}
	if !explicit && (len(commands) != 0 || !reflect.DeepEqual(grants, object{by: object{core: object{}}}) || l.v2.policy != nil && l.v2.policy.explicit) {
		return nil, errors.New("expected explicit grants for this drawing")
	}
	for name := range sources {
		h := l.handles[stringAt(sources, name)]
		if name == "" || h == nil || h.Name != handle(object{"core": name, "source": h.str("source")}).Name {
			return nil, errors.New("invalid core source")
		}
	}
	p := &policy{explicit: explicit, commands: map[string]*Handle{}, allowed: map[string]bool{}}
	for name := range commands {
		h := l.handles[stringAt(commands, name)]
		if name == "" || name == "read" || name == "change" || name == "seen" || h == nil {
			return nil, fmt.Errorf("invalid command %q", name)
		}
		argv, ok := names(h.field("command"))
		if !ok || len(argv) == 0 || argv[0] == "" || h.Name != handle(object{"command": texts(argv), "name": name}).Name {
			return nil, errors.New("invalid command binding")
		}
		for _, arg := range argv {
			if strings.ContainsRune(arg, 0) {
				return nil, errors.New("NUL in command")
			}
		}
		p.commands[name] = h
	}
	for actor, v := range grants {
		scopes, ok := v.(object)
		if !ok || !validActor(actor) {
			return nil, errors.New("invalid grant actor")
		}
		for name, v := range scopes {
			scope, ok := v.(object)
			if !ok || sources[name] == nil {
				return nil, errors.New("invalid grant core")
			}
			selected := actor == by && name == core
			if selected {
				p.access = true
			}
			for key, val := range scope {
				switch key {
				case "edit-others":
					edit, ok := val.(bool)
					if !ok {
						return nil, errors.New("expected boolean edit-others")
					}
					if selected {
						p.edit = edit
					}
				case "commands":
					requested, ok := names(val)
					if !ok {
						return nil, errors.New("expected command names")
					}
					seen := map[string]bool{}
					for _, cmd := range requested {
						if p.commands[cmd] == nil || seen[cmd] {
							return nil, fmt.Errorf("unbound or duplicate command %q", cmd)
						}
						seen[cmd] = true
					}
					if selected {
						p.allowed = seen
					}
				default:
					return nil, fmt.Errorf("unknown grant %q", key)
				}
			}
		}
	}
	return p, nil
}

func (v *evidence) scope(operation string, granted bool) object {
	return object{"boot": v.boot, "actor": v.actor, "core": v.core, "operation": operation, "granted": granted}
}
func (v *evidence) sessionInput(id string) *Handle {
	o := v.scope("session", v.policy.access)
	o["session"] = id
	return handle(o)
}
func (v *evidence) commandInput(out Output) *Handle {
	o := v.scope("command", v.policy.allowed[out.ask])
	o["asked"], o["binding"] = out.ask, nil
	if h := v.policy.commands[out.ask]; h != nil {
		o["binding"] = h.Name
	}
	return handle(o, out.request)
}

func (l *Log) editInput(state State, act int, out Output) *Handle {
	producers := object{}
	foreign := false
	for given := range out.put {
		place := strings.ReplaceAll(given, "*", fmt.Sprintf("#%d", act))
		n := state.holds(place).act
		producers[place] = num(n)
		if n != 0 && l.by(n) != l.v2.actor {
			foreign = true
		}
	}
	if !foreign {
		return nil
	}
	o := l.v2.scope("edit-others", l.v2.policy.edit)
	o["producers"] = producers
	return handle(o, state.name())
}

// Inputs are reconstructed by next (or sessionInput) before comparing
// decisions. A denial is subject to exactly the same check as a grant.
func (l *Log) decision(after int, x *Handle) *Handle {
	if l.v2 == nil || l.v2.policy == nil {
		return l.refusal(after, x)
	}
	op := x.str("operation")
	if op == "command" && l.asks(after) > maxAsks {
		return l.refusal(after, x)
	}
	if x.field("granted") == true {
		return handle(object{"granted": true, "reason": op + " granted by boot"})
	}
	switch op {
	case "session":
		return handle(object{"denied": "session not granted for actor and core"})
	case "edit-others":
		return failed("edit-others not granted for actor and core")
	default:
		return l.refusal(after, x)
	}
}
