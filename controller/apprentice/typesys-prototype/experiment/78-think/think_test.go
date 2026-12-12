package think

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"skyra/typesys-prototype/experiment/node"
	"skyra/typesys-prototype/experiment/readonly"
)

func TestConversation(t *testing.T) {
	n := node.Node{Goal: "inspect", Directory: t.TempDir(), Executables: []string{"ls", "cat"}}
	if err := os.WriteFile(filepath.Join(n.Directory, "one file"), []byte("sample"), 0600); err != nil {
		t.Fatal(err)
	}
	s, err := readonly.Open(n)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c, err := Boot(n)
	if err != nil {
		t.Fatal(err)
	}
	system := c.System()
	replies := []string{`{"program":"tools.ls()"}`, `{"message":"one file"}`, `{"program":"tools.cat(held(4).stdout.lines()[0])"}`, `{"message":"sample"}`}
	var updates []string
	ask := func(sys, delta string) (string, error) {
		if sys != system || strings.Contains(sys, "tools.grep(") {
			t.Fatal("prompt changed or advertised ungranted command")
		}
		updates = append(updates, delta)
		return replies[len(updates)-1], nil
	}
	for i, user := range []string{"list", "read it"} {
		msg, err := c.Turn(user, ask, s.Exec)
		if err != nil || msg != []string{"one file", "sample"}[i] {
			t.Fatal(msg, err)
		}
	}
	for i, tail := range []string{"user=$2 next=$3", "user=$2 next=$5", "user=$5 next=$6", "user=$5 next=$9"} {
		if !strings.HasSuffix(updates[i], tail) {
			t.Fatal(updates[i])
		}
	}
	if !strings.Contains(updates[1], "one file") || strings.Contains(updates[2], "one file") || !strings.Contains(updates[3], "sample") {
		t.Fatal(updates)
	}
}

func TestRefusalAndRecovery(t *testing.T) {
	if _, err := Boot(node.Node{Executables: []string{"bash"}}); err == nil {
		t.Fatal("accepted bash")
	}
	c, err := Boot(node.Node{Executables: []string{"ls"}})
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	msg, err := c.Turn("test", func(_, delta string) (string, error) {
		calls++
		if calls == 1 {
			return `{"program":"tools.cat(received.goal)"}`, nil
		}
		if !strings.Contains(delta, "refused") {
			t.Fatal(delta)
		}
		return `{"message":"cannot read"}`, nil
	}, func(node.Exec) node.Observation { t.Fatal("unexpected exec"); return node.Observation{} })
	if err != nil || msg != "cannot read" {
		t.Fatal(msg, err)
	}
}

func TestDirectoryAcrossTurns(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	n := node.Node{Goal: "child", Directory: root, Executables: []string{"pwd"}}
	sh, err := readonly.Open(n)
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	c, err := Boot(n)
	if err != nil {
		t.Fatal(err)
	}
	system := c.System()
	count := 0
	ask := func(sys, delta string) (string, error) {
		count++
		if sys != system {
			t.Fatal("cache prefix changed")
		}
		if count > 1 && !strings.Contains(delta, "cwd=\""+child+"\"") {
			t.Fatal(delta)
		}
		switch count {
		case 1:
			return `{"program":"cd(received.goal)"}`, nil
		case 3:
			return `{"program":"tools.pwd()"}`, nil
		case 4:
			if !strings.Contains(delta, child+`\n`) {
				t.Fatal(delta)
			}
		}
		return `{"message":"ok"}`, nil
	}
	for _, user := range []string{"enter", "where"} {
		if _, err = c.Turn(user, ask, sh.Exec); err != nil {
			t.Fatal(err)
		}
	}
	if count != 4 {
		t.Fatal(count)
	}
}

func TestPathsAcrossProgramsAndTurns(t *testing.T) {
	root := t.TempDir()
	child := filepath.Join(root, "archive")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	for path, body := range map[string]string{
		"same.txt":         "root same.txt\n",
		"archive/same.txt": "nested\n",
		"archive/target":   "same.txt\n",
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	n := node.Node{Goal: "archive", Directory: root, Executables: []string{"cat", "ls", "grep", "pwd"}}
	sh, err := readonly.Open(n)
	if err != nil {
		t.Fatal(err)
	}
	defer sh.Close()
	c, err := Boot(n)
	if err != nil {
		t.Fatal(err)
	}
	// $2 is the user's first message. $4 holds the listing from before cd.
	programs := []string{
		`r=tools.ls()
folder=r.stdout.lines()[0]
saved=r.stdout.lines()[1]
a=tools.ls(folder)
old=cd(folder)
if old.cwd.text != r.cwd.text or a.origin.text != tools.pwd().stdout.lines()[0].text:
    fail("wrong call directory or listing origin")
`,
		`for path in [saved,held(4).stdout[1],r.stdout[1:2],words(r.stdout,"same.txt")]:
    check=tools.cat(path)
    if check.stdout.text!="root same.txt\n" or check.cwd.text!=a.origin.text or check.argv[1].text!="same.txt":
        fail("lost root or changed raw argument")
if tools.cat(held(2)).stdout.text!="nested\n":
    fail("user text ignored cwd")
if tools.cat(folder+a.stdout[0]).stdout.text!="nested\n":
    fail("join used the right operand's origin")
if tools.grep(saved,saved).stdout.text!="root same.txt\n":
    fail("grep rewrote the pattern or missed the path")
relative=tools.cat(a.stdout[1])
cd()
if tools.cat(relative.stdout[0]).stdout.text!="nested\n":
    fail("ordinary tool lost its cwd")
if tools.cat(a.stdout.lines()[0]).stdout.text!="nested\n":
    fail("listing lost the listed directory")
cd(folder)
cd(folder)
`,
	}
	for i, prog := range programs {
		asks := 0
		_, err = c.Turn("same.txt", func(_, delta string) (string, error) {
			asks++
			if asks == 1 {
				body, _ := json.Marshal(map[string]string{"program": prog})
				return string(body), nil
			}
			if !strings.Contains(delta, `"Kind":"continue"`) {
				t.Fatalf("program %d: %s", i, delta)
			}
			return `{"message":"ok"}`, nil
		}, sh.Exec)
		if err != nil || asks != 2 || c.frame.WorkingDirectory != child {
			t.Fatal(err, asks, c.frame.WorkingDirectory)
		}
	}
}

func TestSavedFlag(t *testing.T) {
	n := node.Node{Goal: "list", Directory: t.TempDir(), Executables: []string{"ls"}}
	c, err := Boot(n)
	if err != nil {
		t.Fatal(err)
	}
	shell, err := readonly.Open(n)
	if err != nil {
		t.Fatal(err)
	}
	defer shell.Close()
	i := 0
	_, err = c.Turn("list", func(system, delta string) (string, error) {
		if !strings.Contains(system, "tools.ls.flags.a") || strings.Contains(system, "tools.grep.flags.i") {
			t.Fatal(system)
		}
		i++
		switch i {
		case 1:
			return `{"program":"show_hidden = tools.ls.flags.a"}`, nil
		case 2:
			return `{"program":"tools.ls(show_hidden)"}`, nil
		default:
			if !strings.Contains(delta, `"argv":["ls","-a"]`) {
				t.Fatal(delta)
			}
			return `{"message":"ok"}`, nil
		}
	}, shell.Exec)
	if err != nil || i != 3 {
		t.Fatal(err, i)
	}
}
