package act

import (
	"strings"
	"testing"
)

func TestPersistentPrograms(t *testing.T) {
	var s Session
	var statuses []Status
	f := frame()
	n := &Notifications{Turn: 4, Emit: func(e Status) { statuses = append(statuses, e) }}
	for _, source := range []string{
		`items = []
read = tools.ls
def progress():
    return notify("reading","Listing the folder",received)
items.append("a")
`,
		`items.append("b")
r=read()
a=progress()
if not a.ok or a.seq != 1 or len(items)!=2:
    fail(a.reason)
notify(kind="note", text="Done",ref=r.stdout)
`,
	} {
		end := s.Run(f, source, &fake{}, n)
		if end.Kind != "continue" {
			t.Fatalf("%+v: %v", end, end.Refusal)
		}
	}
	if len(statuses) != 2 || statuses[0].Ref != "$1" || statuses[1].Ref != "$3" || statuses[1].Seq != 2 || statuses[1].Turn != 4 {
		t.Fatal(statuses)
	}
}

func TestNotifications(t *testing.T) {
	var s Session
	var got []Status
	n := &Notifications{Turn: 1, Emit: func(e Status) { got = append(got, e) }}
	f := frame()
	end := s.Run(f, `
for bad in [notify("wrong","invalid"),notify("note","two\nlines"),notify("note",received.text),notify("reading","invalid ref", True),notify("note","abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyzabc")]:
    if bad.ok or not bad.reason:
        fail("bad status accepted")
for i in range(23):
    receipt=notify("searching","Searching",received)
if receipt.ok or receipt.seq != 0 or receipt.dropped!=3:
    fail("missing dropped count")
`, &fake{}, n)
	if end.Kind != "continue" || len(got) != 20 || f.Next != 2 || end.Calls != 0 || n.Dropped != 3 {
		t.Fatal(end, end.Refusal, len(got), f.Next, n.Dropped)
	}
	end = s.Run(f, "tools.ls(receipt)", &fake{}, n)
	if end.Kind != "refused" || !strings.Contains(end.Refusal.Why, "not a handle") {
		t.Fatal(end)
	}
}
