package act

import (
	"fmt"
	"sort"
	"strings"

	"go.starlark.net/starlark"
	"go.starlark.net/starlarkstruct"
)

// An executable remains callable. Its flag handles point into the interface
// the frame received and can be saved just like other handles.
type executable struct {
	*starlark.Builtin
	flags *starlarkstruct.Module
}

func (e *executable) AttrNames() []string { return []string{"flags"} }
func (e *executable) Attr(name string) (starlark.Value, error) {
	if name == "flags" {
		return e.flags, nil
	}
	return nil, nil
}

func bindFlags(b *starlark.Builtin, flags map[string]string) *executable {
	ns := "tools." + b.Name() + ".flags"
	members := starlark.StringDict{}
	for k := range flags {
		members[k] = &Handle{[]part{{addr: ns + "." + k, flagOwner: b.Name(), v: "-" + k}}}
	}
	return &executable{b, &starlarkstruct.Module{Name: ns, Members: members}}
}

func flagDocs(b *strings.Builder, name string, flags map[string]string) {
	keys := make([]string, 0, len(flags))
	for k := range flags {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(b, "    tools.%s.flags.%s  -%s  %s\n", name, k, k, flags[k])
	}
}
