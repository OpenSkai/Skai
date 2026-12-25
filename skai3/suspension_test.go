package main

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestV2CommandSuspension(t *testing.T) {
	source := body(`
if memory["value"]==None and z["value"]=="slow":
    return new({"ask":"read"},[new(1),new({"read":["p"]})])
if memory["value"]==1:
    return new({"ask":"wait"},[new(2),new(None)])
return new({"done":True,"put":{"p":0}},[new("held")])`)
	path := filepath.Join(t.TempDir(), "drawing")
	p := openPage(t, path, "A", "slot", folder(t, map[string]string{"slot.star": source}), policyFile(t, `{"grants":{"A":{"slot":{"commands":["wait"]}}},"commands":{"wait":["/bin/sleep","0.2"]}}`))
	queue := p.e.SuspendCommands()
	data, err := encode(sceneRequest(p.v, "slow", "slow"))
	engineCheck(t, err)
	answer, d, _, implicit, err := p.e.Act(p.session, data, 1)
	engineCheck(t, err)
	if answer != nil || d != 0 || implicit != 1 {
		t.Fatal(string(answer), d, implicit)
	}
	p.put("fast", "now")
	select {
	case resume := <-queue:
		reply, d, _, err := resume(2)
		engineCheck(t, err)
		got := studioObject(t, reply)
		if got["id"] != "slow" || !strings.Contains(stringAt(got, "failed"), "changed since it was read") || d != 0 {
			t.Fatal(got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("command never resumed")
	}
	engineCheck(t, p.e.Close())
	replayDrawing(t, path)
}
