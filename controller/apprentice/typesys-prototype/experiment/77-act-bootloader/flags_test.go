package boot

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"skyra/typesys-prototype/experiment/readonly"
)

func TestFlagHandles(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"sub/.hidden", "sub/-i"} {
		if err := os.WriteFile(filepath.Join(root, file), []byte("Hello\nsecond\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	n := Node{Goal: "hello", Directory: root, Executables: []string{"ls", "grep", "cat", "wc", "du", "file"}}
	shell, err := readonly.Open(n)
	if err != nil {
		t.Fatal(err)
	}
	defer shell.Close()
	c := Boot(n)
	if !strings.Contains(c.Prompt(), "tools.grep.flags.i") || c.Prompt() != c.Prompt() {
		t.Fatal(c.Prompt())
	}
	r := c.Run(`
folder=tools.ls().stdout[0]
visible=tools.ls(folder)
if visible.stdout.text!="-i\n":
    fail("unexpected default listing")
allfiles=tools.ls(tools.ls.flags.a,folder)
if len(allfiles.stdout.lines())!=2:
    fail("hidden file not listed")
meta=tools.ls(tools.ls.flags.l,tools.ls.flags.h,folder)
if "13B" not in meta.stdout.text:
    fail(meta.stdout.text)
path=visible.stdout[0]
flags=tools.grep.flags
found=tools.grep(flags.i,flags.n,received.goal,path)
if found.stdout.text!="1:Hello\n" or found.argv[3].text!="hello" or found.argv[4].text!="-i":
    fail(found.stderr.text)
if tools.grep(flags.F,flags.v,flags.c,received.goal,path).stdout.text.strip()!="2":
    fail("unexpected inverse count")
if tools.wc(tools.wc.flags.l,path).stdout.text.strip()!="2":
    fail("wrong line count")
if "1" not in tools.cat(tools.cat.flags.n,path).stdout.text:
    fail("missing line number")
if tools.du(tools.du.flags.h,folder).stdout.text!="26B\n":
    fail("wrong size")
if tools.file(tools.file.flags.b,path).exit.text!="0":
    fail("file -b failed")
done(found.stdout,received.goal,found.stdout)
`, shell.Exec)
	if r.End.Kind != "done" {
		t.Fatalf("%v: %v", r.End, r.End.Refusal)
	}
	if !strings.Contains(strings.Join(r.End.Steps, "\n"), "tools.grep.flags.i") {
		t.Fatal(r.End.Steps)
	}
}

func TestFlagOwnership(t *testing.T) {
	c := Boot(Node{Goal: "file", Directory: ".", Executables: []string{"cat", "grep", "ls"}})
	for _, program := range []string{
		`tools.cat(tools.grep.flags.n,received.goal)`,
		`tools.cat(received.goal,tools.cat.flags.n)`,
		`tools.ls(tools.ls.flags.z)`,
		`tools.cat("-n",received.goal)`,
		`tools.ls(tools.ls.flags.a+received.goal)`,
		`cd(tools.ls.flags.a)`,
	} {
		r := c.Run(program, func(e Exec) Observation { t.Fatalf("unexpected exec: %+v", e); return Observation{} })
		if r.End.Kind != "refused" {
			t.Fatal(program, r.End)
		}
	}
	if strings.Contains(c.Prompt(), "tools.wc.flags") {
		t.Fatal("ungranted flag in prompt")
	}
}
