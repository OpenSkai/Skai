package act

import (
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// Declare initializes an image binding once, without replacing a restored value.
func (s *Session) Declare(name string) {
	if s.globals == nil {
		s.globals = starlark.StringDict{}
		s.literals = map[site]string{}
	}
	if _, ok := s.globals[name]; !ok {
		s.globals[name] = starlark.None
	}
}

type Binding struct {
	Name  string
	Ref   string
	Value any
}

// Bindings exposes data, never live interpreter objects. The caller must treat
// held objects as immutable. Local containers are copied for turn snapshots.
func (s *Session) Bindings() []Binding {
	var result []Binding
	for _, k := range s.Names() {
		v := s.globals[k]
		if v == nil {
			continue
		}
		b := Binding{Name: k}
		if h, ok := v.(*Handle); ok {
			var refs []string
			for _, p := range h.parts {
				refs = append(refs, p.key())
			}
			b.Ref = strings.Join(refs, "+")
			b.Value = h.value()
		} else {
			remaining := 4096
			b.Value = (*Selection)(nil).inspectValue(v, &remaining, 0)
		}
		result = append(result, b)
	}
	return result
}

type localSequence struct {
	starlark.Indexable
	selection *Selection
}

// A nil selection is a session snapshot and must not affect tool visibility.
func (s *Selection) inspectValue(v starlark.Value, remaining *int, depth int) any {
	*remaining--
	if depth > 12 || *remaining < 0 {
		return "…"
	}
	switch x := v.(type) {
	case *Handle:
		if s != nil {
			s.hide(x)
		}
		return x.value()
	case *starlarkstruct.Struct:
		if s != nil {
			fields := map[string]any{}
			for _, name := range x.AttrNames() {
				if *remaining <= 0 {
					fields["…"] = "truncated"
					break
				}
				field, _ := x.Attr(name)
				fields[name] = s.inspectValue(field, remaining, depth+1)
			}
			return fields
		}
	case starlark.String:
		return string(x)
	case starlark.NoneType:
		return nil
	case starlark.Bool:
		return bool(x)
	case starlark.Int:
		if i, ok := x.Int64(); ok {
			return i
		}
	case starlark.Float:
		return x.String()
	case *starlark.Dict:
		m := map[string]any{}
		for _, k := range x.Keys() {
			if *remaining <= 0 {
				m["…"] = "truncated"
				break
			}
			item, _, _ := x.Get(k)
			key, ok := starlark.AsString(k)
			if !ok {
				key = k.String()
			}
			m[key] = s.inspectValue(item, remaining, depth+1)
		}
		return m
	case *starlark.List, starlark.Tuple:
		seq := v.(starlark.Indexable)
		items := []any{}
		for i := 0; i < seq.Len(); i++ {
			if *remaining <= 0 {
				items = append(items, "…")
				break
			}
			items = append(items, s.inspectValue(seq.Index(i), remaining, depth+1))
		}
		return items
	}
	return v.String()
}
