package writes_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	images "skyra/typesys-prototype/experiment/79-runtime-images"
	plan "skyra/typesys-prototype/experiment/80-plan-from-spec"
	writes "skyra/typesys-prototype/experiment/85-first-writes"
	"skyra/typesys-prototype/experiment/85-first-writes/think"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

func TestWorkspace(t *testing.T) {
	dir, outside := t.TempDir(), t.TempDir()
	shell, err := writes.OpenAt(nil, node.Node{Directory: dir, Executables: writes.Names()})
	if err != nil {
		t.Fatal(err)
	}
	defer shell.Close()
	call := func(success bool, args ...string) string {
		t.Helper()
		o := shell.Exec(node.Exec{Directory: dir, Argv: args})
		if (o.Exit == 0) != success {
			t.Fatal(args, o)
		}
		return o.Stdout
	}
	call(true, "mkdir", "a")
	call(false, "mkdir", "a")
	call(false, "mkdir", "../escape")
	call(false, "write", "a/test")
	call(true, "write", "a/test", "secret\naaa")
	call(false, "write", "a/test", "other")
	call(false, "edit", "a/test", "aa", "ambiguous")
	call(false, "edit", "a/test", "", "empty")
	call(false, "edit", "a/test", "missing", "other")
	call(false, "cat", "a/test")
	target := filepath.Join(dir, "a/test")
	link := filepath.Join(outside, "original")
	if err := os.Link(target, link); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Fatal(err)
	}
	call(false, "edit", "escape/original", "aaa", "fail")
	call(false, "mkdir", "escape/new")
	call(false, "write", "escape/file", "fail")
	result := shell.Exec(node.Exec{Directory: dir, Argv: []string{"edit", "test", "aaa", "bbb"}, Origins: []string{"", filepath.Join(dir, "a")}})
	if result.Exit != 0 || strings.Contains(result.Stdout, "secret") || !strings.Contains(result.Stdout, "+bbb") {
		t.Fatal(result)
	}
	for file, want := range map[string]string{link: "secret\naaa", target: "secret\nbbb"} {
		data, err := os.ReadFile(file)
		if err != nil || string(data) != want {
			t.Fatal(err, string(data))
		}
	}
}

func TestDelegatedWrites(t *testing.T) {
	dir := t.TempDir()
	h, err := capabilities.New([]string{"write"})
	if err != nil || !strings.Contains(h.List(), `"mutates": true`) {
		t.Fatal(err, h.List())
	}
	if _, err := think.Boot(node.Node{Directory: dir, Executables: []string{"write"}}, h); err == nil {
		t.Fatal("Think acquired write")
	}
	const tree = `goal: Review the result
image: think
directory: .
executables: [write]
children:
  - goal: Create hello.txt containing Welcome
    image: act
    directory: .
    executables: [write]
`
	chat, err := think.Boot(node.Node{Goal: "draft", Directory: dir, Executables: []string{}}, h)
	if err != nil {
		t.Fatal(err)
	}
	proposed, err := plan.Load([]byte(tree))
	if err != nil {
		t.Fatal(err)
	}
	draft, err := json.Marshal(map[string]any{"tree": proposed})
	if err != nil {
		t.Fatal(err)
	}
	step := 0
	_, err = chat.Run("make a file", images.Driver{Exec: func(e node.Exec) node.Observation {
		if e.Argv[0] != capabilities.Command {
			t.Fatal("unexpected call", e)
		}
		return h.Exec(e)
	}, Ask: func(_, delta string) (string, error) {
		step++
		switch step {
		case 1:
			return `{"program":"caps=tools.capabilities()"}`, nil
		case 2:
			return `{"program":"tools.write('hello.txt','Welcome')"}`, nil
		case 3:
			if !strings.Contains(delta, "refused") {
				t.Fatal(delta)
			}
			return string(draft), nil
		case 4:
			if !strings.Contains(delta, "hello.txt") {
				t.Fatal(delta)
			}
		}
		return `{"message":"Review $tree"}`, nil
	}})
	if err != nil || step != 4 {
		t.Fatal(err, step)
	}
	if _, err := os.Stat(filepath.Join(dir, "hello.txt")); !os.IsNotExist(err) {
		t.Fatal("proposal wrote to disk")
	}
	var reviewed string
	for _, value := range chat.Snapshot().Held {
		if text, ok := value.(string); ok && strings.Contains(text, "goal: Review the result") {
			reviewed = text
		}
	}
	if reviewed == "" {
		t.Fatal("missing tree")
	}
	calls := 0
	session := func() (plan.Session, error) {
		return plan.Session{Close: func() {}, Ask: func(system, input string) (string, error) {
			calls++
			if calls == 1 {
				return `r=tools.write(words(received.goal,"hello.txt"),words(received.goal,"Welcome"))
if r.exit.text != "0":
    give_up()
done(r.stdout,received.goal,r.stdout)`, nil
			}
			if strings.Contains(system, "tools.write(") {
				t.Fatal("Think bound a writer")
			}
			return `{"message":"Reviewed"}`, nil
		}}, nil
	}
	if _, err := plan.NewLoader(session).RunTree([]byte(tree), dir); err == nil || calls != 0 {
		t.Fatal("default grants", err)
	}
	loader := plan.NewLoaderFor(h, session)
	if _, err := loader.RunTree([]byte(strings.Replace(tree, "[write]", "[]", 1)), dir); err == nil || calls != 0 {
		t.Fatal("child escalation", err)
	}
	receipt := ""
	loader.OnChange = func(dir, text string) { receipt += text }
	answer, err := loader.RunTree([]byte(reviewed), dir)
	if err != nil || answer != "Reviewed" || !strings.Contains(receipt, "+Welcome") {
		t.Fatal(answer, err, receipt)
	}
	data, err := os.ReadFile(filepath.Join(dir, "hello.txt"))
	if err != nil || string(data) != "Welcome" {
		t.Fatal(string(data), err)
	}
}
