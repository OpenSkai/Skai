package project

import (
	"strings"
	"testing"
)

func TestWorkspacePlan(t *testing.T) {
	r := fixture(t)
	const defs = `package example
// Session preserves user state.
type Session[T any] struct{}
// Store holds a contract.
type Store interface {
 // Restore recovers prior state.
 Restore(id string) error
}
func Helper(){}
`
	const methods = `package example
// Restore reads state.
// It preserves identity.
func (s *Session[T]) Restore(id string) error {return nil}
`
	write(t, r, "types.go", defs)
	write(t, r, "methods.go", methods)
	s := scan(t, r)
	p := s.Project
	pkg, _ := find(t, p, "example")
	file, f := find(t, p, "types.go")
	owner, n := find(t, p, "Session")
	method, m := find(t, p, "Session.Restore")
	if f.Parent != pkg || n.Parent != file || m.Parent != owner || m.Kind != "method" || m.IntentSource != "comment" || p.Intents[m.Intent] != "Restore reads state.\nIt preserves identity." || m.Signature != "func (s *Session[T]) Restore(id string) error" {
		t.Fatal(f, n, m)
	}
	iface, i := find(t, p, "Store")
	requirement, req := find(t, p, "Restore")
	if i.Kind != "interface" || req.Parent != iface || req.Implementation != "" || req.Signature != "Restore(id string) error" || p.Intents[req.Intent] != "Restore recovers prior state." {
		t.Fatal(i, req)
	}
	_, helper := find(t, p, "Helper")
	if helper.Intent != "" {
		t.Fatal("invented goal")
	}
	if text, err := Source(r, p.Implementations[n.Implementation], ""); err != nil || text != "type Session[T any] struct{}" {
		t.Fatal(text, err)
	}
	if err := p.SetIntent(method, "Human responsibility"); err != nil {
		t.Fatal(err)
	}
	save(t, r, s)
	write(t, r, "methods.go", strings.Replace(methods, "reads", "loads", 1))
	write(t, r, "types.go", strings.Replace(defs, "recovers", "loads", 1))
	next := scan(t, r)
	after := next.Project
	if after.Intents[after.Nodes[method].Intent] != "Human responsibility" || after.Nodes[method].IntentSource != "human" || after.Nodes[method].Implementation != m.Implementation {
		t.Fatal(after.Nodes[method])
	}
	if after.Nodes[requirement].Intent == req.Intent || after.Intents[req.Intent] == "" {
		t.Fatal("lost immutable documentation history")
	}
	after.SetIntent(requirement, "")
	save(t, r, next)
	again := scan(t, r)
	if again.Project.Nodes[requirement].Intent != "" || len(again.Project.Nodes) != len(p.Nodes) {
		t.Fatal("cleared slot repopulated or duplicated")
	}
	write(t, r, "types.go", strings.Replace(defs, "Restore(id string) error", "", 1))
	if !scan(t, r).Project.Nodes[requirement].Absent {
		t.Fatal("removed requirement silently lost")
	}
}
