package act

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// Images bind suites independently of executable grants. A method takes
// either no operand or one observed node (or ID). Reads follow project focus.
func (r *run) bindDiscovery(tools starlark.StringDict) {
	for name, value := range tools {
		e, ok := value.(*executable)
		if !ok {
			e = bindFlags(value.(*starlark.Builtin), nil)
			tools[name] = e
		}
		if name == "tree" && r.f.Selection != nil && r.f.Selection.OnDemand {
			e.help = r.help("project")
		} else {
			e.help = r.help(name)
		}
	}
	if s := r.f.Selection; s != nil && s.OnDemand {
		tools["help"] = r.help("index")
		if tree := tools["tree"]; tree != nil {
			tools["project"] = tree
		}
	}
	if r.f.Selection == nil || tools["tree"] == nil {
		return
	}
	for name, operations := range r.f.Selection.Suites {
		members := starlark.StringDict{"help": r.help(name)}
		for _, op := range operations {
			if op == "draft_revision" {
				continue
			}
			if name == "conversion" && (op == "verify" || op == "build") {
				members[op] = starlark.NewBuiltin(op, r.nativeCheck)
				continue
			}
			if name == "conversion" && op == "draft" {
				members[op] = starlark.NewBuiltin("conversion.draft", r.newDraft)
				continue
			}
			members[op] = starlark.NewBuiltin(name+"."+op, func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
				var input starlark.Value
				if err := starlark.UnpackArgs(op, args, kw, "node?", &input); err != nil {
					return nil, err
				}
				argv := []string{name, op, r.f.Selection.Focus}
				if input != nil {
					if h, ok := input.(*Handle); ok {
						if m, ok := h.value().(map[string]any); ok {
							id, ok := m["id"].(string)
							if !ok {
								return nil, fmt.Errorf("expected a node or node ID")
							}
							input = starlark.String(id)
						}
					}
					id, err := scalar(input)
					if err != nil {
						return nil, err
					}
					argv = append(argv, id)
				}
				return r.discover(argv, true)
			})
		}
		if name == "conversion" && r.f.Selection.LocalInspection {
			for op, fn := range members {
				if op != "help" {
					members[op] = &documentedOperation{fn.(*starlark.Builtin), r.help(name + "." + op)}
				}
			}
		}
		tools[name] = &starlarkstruct.Module{Name: "tools." + name, Members: members}
	}
}

type documentedOperation struct {
	*starlark.Builtin
	help *starlark.Builtin
}

func (d *documentedOperation) AttrNames() []string { return []string{"help"} }
func (d *documentedOperation) Attr(name string) (starlark.Value, error) {
	if name == "help" {
		return d.help, nil
	}
	return nil, nil
}

func (r *run) help(name string) *starlark.Builtin {
	return starlark.NewBuiltin("help", func(_ *starlark.Thread, _ *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
		if s := r.f.Selection; s != nil && s.OnDemand && (name == "index" || name == "conversion") {
			var topic starlark.Value
			if err := starlark.UnpackArgs("help", args, kw, "topic?", &topic); err != nil {
				return nil, err
			}
			target := name
			if topic != nil {
				text, err := scalar(topic)
				if err != nil {
					return nil, err
				}
				if name == "conversion" {
					target += "." + text
				} else {
					target = text
				}
			}
			return r.discover([]string{"help", target}, false)
		}
		if name == "capabilities" && len(args) == 1 && len(kw) == 0 {
			target, err := scalar(args[0])
			if err != nil {
				return nil, err
			}
			return r.discover([]string{"help", target}, false)
		}
		if len(args)+len(kw) != 0 {
			return nil, fmt.Errorf("%s.help takes no arguments", name)
		}
		return r.discover([]string{"help", name}, false)
	})
}

func (r *run) discover(argv []string, structured bool) (starlark.Value, error) {
	if r.calls >= MaxCalls {
		return nil, fmt.Errorf("program call limit reached")
	}
	step := "final: " + argv[0] + " " + argv[1]
	result, err := r.call(step, argv, nil)
	if err != nil {
		return nil, err
	}
	if argv[0] == "conversion" && strings.HasPrefix(argv[1], "draft_") {
		result["argv"] = []any{"conversion", argv[1], argv[2]}
	}
	proposal := argv[0] == "conversion" && argv[1] == "propose"
	if argv[0] == "conversion" && (argv[1] == "verify" || argv[1] == "build") {
		result["argv"] = []any{argv[0], argv[1], argv[3]}
	}
	if proposal {
		result["argv"] = []any{argv[0], argv[1]}
	}
	if structured && result["exit"] == 0 {
		raw, _ := result["stdout"].(string)
		var fields map[string]any
		if err = json.Unmarshal([]byte(raw), &fields); err != nil {
			return nil, fmt.Errorf("invalid suite response: %w", err)
		}
		delete(result, "stdout")
		if proposal {
			delete(fields, "proposal")
		}
		for k, v := range fields {
			if _, reserved := result[k]; !reserved {
				result[k] = v
			}
		}
	}
	return r.arrive(step, result), nil
}

// Native operations accept an existing whole observation. Neither source nor
// verification fingerprints can be supplied as Starlark arguments.
func (r *run) nativeCheck(_ *starlark.Thread, b *starlark.Builtin, args starlark.Tuple, kw []starlark.Tuple) (starlark.Value, error) {
	var v starlark.Value
	if err := starlark.UnpackArgs(b.Name(), args, kw, "candidate", &v); err != nil {
		return nil, err
	}
	h, err := handleArg(b.Name(), 0, v)
	if err != nil {
		return nil, err
	}
	ref, m, err := r.candidate(h, b.Name())
	if err != nil {
		return nil, err
	}
	argv, _ := m["argv"].([]any)
	if b.Name() == "build" && (argv[1] != "verify" || m["status"] != "matched") {
		return nil, fmt.Errorf("build needs a matched verify result")
	}
	input := map[string]any{}
	for _, k := range []string{"node", "tree_id", "branch", "head", "revision", "candidate", "verified", "checks"} {
		input[k] = m[k]
	}
	if m["samples"] != nil {
		input["samples"] = m["samples"]
	}
	raw, err := json.Marshal(input)
	if err != nil {
		return nil, err
	}
	return r.discover([]string{"conversion", b.Name(), r.f.Selection.Focus, ref, string(raw)}, true)
}

func (r *run) candidate(h *Handle, op string) (string, map[string]any, error) {
	p, err := h.whole()
	if err != nil {
		return "", nil, err
	}
	id, err := strconv.Atoi(strings.TrimPrefix(p.addr, "$"))
	m, _ := r.f.Held[id].(map[string]any)
	argv, _ := m["argv"].([]any)
	if err != nil || p.addr != fmt.Sprintf("$%d", id) || m["type"] != "reconstruction" || len(argv) < 2 || argv[0] != "conversion" || (argv[1] != "reconstruct" && argv[1] != "verify") {
		return "", nil, fmt.Errorf("%s needs a whole reconstruction or verification handle", op)
	}
	return p.addr, m, nil
}
