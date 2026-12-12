package boot

import (
	"reflect"
	"strings"
	"testing"
)

const readFirst = `
listing = tools.ls()
if listing.exit.text != "0":
    give_up()
r = tools.cat(listing.stdout.lines()[0])
done(r.stdout, received.goal, r.stdout)
`

func TestBootAndResume(t *testing.T) {
	n := Node{Goal: "Read the first file", Directory: "/example", Executables: []string{"ls", "cat"}}
	core := Boot(n)
	n.Executables[0] = "other"
	for _, s := range []string{n.Goal, n.Directory, "tools.ls(", "tools.cat("} {
		if !strings.Contains(core.Prompt(), s) {
			t.Fatalf("missing %q in prompt", s)
		}
	}
	run := func() Result {
		want := []Exec{{Directory: "/example", Argv: []string{"ls"}}, {Directory: "/example", Argv: []string{"cat", "one file"}, Origins: []string{"", "/example"}}}
		replies := []Observation{{Stdout: "one file\ntwo\n"}, {Stdout: "hello"}}
		i := 0
		result := core.Run(readFirst, func(e Exec) Observation {
			if i >= len(want) || !reflect.DeepEqual(e, want[i]) {
				t.Fatalf("unexpected exec %d: %#v", i, e)
			}
			i++
			return replies[i-1]
		})
		if i != 2 || result.End.Kind != "done" || !strings.Contains(result.End.Final, ".stdout") {
			t.Fatalf("end: %+v", result.End)
		}
		return result
	}
	if !reflect.DeepEqual(run(), run()) {
		t.Fatal("same inputs yielded different frames or returns")
	}
}

func TestFailedListingStopsBeforeCat(t *testing.T) {
	core := Boot(Node{Goal: "Read the first file", Directory: "/example", Executables: []string{"ls", "cat"}})
	r := core.Run(readFirst, func(e Exec) Observation {
		if e.Argv[0] != "ls" {
			t.Fatal(e)
		}
		return Observation{Exit: 1, Stderr: "unreadable"}
	})
	if r.End.Kind != "give-up" || r.End.Calls != 1 {
		t.Fatalf("%+v", r.End)
	}
}

func TestOnlyGrantedExecutables(t *testing.T) {
	core := Boot(Node{Goal: "List files", Directory: "/example", Executables: []string{"ls"}})
	for _, program := range []string{"tools.cat(received.directory)", "delegate()"} {
		r := core.Run(program, func(e Exec) Observation { t.Fatal(e); return Observation{} })
		if r.End.Kind != "refused" {
			t.Fatalf("%s: %+v", program, r.End)
		}
	}
}
