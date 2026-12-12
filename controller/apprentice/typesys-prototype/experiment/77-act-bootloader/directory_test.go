package boot

import (
	"os"
	"path/filepath"
	"skyra/typesys-prototype/experiment/readonly"
	"testing"
)

func TestWorkingDirectory(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "sub folder")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(child, "file"), []byte("data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(child, "outside")); err != nil {
		t.Fatal(err)
	}
	n := Node{Goal: "sub folder", Directory: root, Executables: []string{"pwd", "ls", "cat"}}
	sh, err := readonly.Open(n)
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	c := Boot(n)
	r := c.Run(`
cd(received.directory + received.goal)
file = tools.ls().stdout.lines()[0]
r = tools.cat(file)
if r.stdout.text != "data":
    give_up()
cd("..")
cd(received.goal)
cd()
done(r.stdout,received.goal,r.stdout)
`, sh.Exec)
	if r.End.Kind != "done" || r.Frame.WorkingDirectory != root {
		t.Fatalf("%+v %v", r.End, r.End.Refusal)
	}
	for _, program := range []string{
		`cd(received.goal); cd(tools.ls().stdout.lines()[0])`,
		`cd(received.goal); cd(tools.ls().stdout.lines()[1])`,
		`cd(received.goal); cd(received.goal)`,
	} {
		r = c.Run(program, sh.Exec)
		if r.End.Kind != "refused" || r.Frame.WorkingDirectory != child {
			t.Fatalf("%s: %+v", program, r)
		}
	}
	r = c.Run(`cd("..")`, sh.Exec)
	if r.End.Kind != "refused" || r.Frame.WorkingDirectory != root {
		t.Fatal(r)
	}
}
