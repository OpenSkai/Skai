package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"syscall"
	"time"

	"skyra/typesys-prototype/act"
	think "skyra/typesys-prototype/experiment/78-think"
	"skyra/typesys-prototype/experiment/node"
)

type exchange struct{ Delta, Response string }
type call struct {
	Request node.Exec
	Result  node.Observation
}
type turnRecord struct {
	User      string
	Exchanges []exchange
	Calls     []call
	Status    []statusEvent
	Reply     string
	Dropped   int
}
type history struct {
	Version    int
	Node       node.Node
	System     string
	ProviderID string
	Turns      []turnRecord
}

type store struct {
	dir  string
	lock *os.File
	history
}

var validID = regexp.MustCompile(`^[a-fA-F0-9]{8}(-[a-fA-F0-9]{4}){3}-[a-fA-F0-9]{12}$`)

func openStore(base, id string) (*store, error) {
	if !validID.MatchString(id) {
		return nil, errors.New("invalid conversation ID")
	}
	dir := filepath.Join(base, id)
	if err := os.MkdirAll(filepath.Join(dir, "provider"), 0700); err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, "lock"), os.O_RDWR|os.O_CREATE, 0600)
	if err != nil {
		return nil, err
	}
	for i := 0; i < 25; i++ {
		err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err != syscall.EWOULDBLOCK {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	if err != nil {
		lock.Close()
		return nil, fmt.Errorf("conversation busy: %w", err)
	}
	s := &store{dir: dir, lock: lock}
	data, err := os.ReadFile(filepath.Join(dir, "history.json"))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(data, &s.history)
	}
	if err != nil || s.Version != 1 || len(s.Turns) == 0 {
		lock.Close()
		return nil, errors.New("unreadable or incompatible conversation, original kept")
	}
	return s, nil
}

// Commit only complete turns. A crash leaves the preceding snapshot intact.
func (s *store) save() error {
	f, err := os.CreateTemp(s.dir, ".pending-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(s.history)
	if err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), filepath.Join(s.dir, "history.json"))
}

// Replay never receives live model or filesystem adapters. Compare the entire
// input and effect sequence, including origins, before allowing another turn.
func (h *history) replay(core *think.Core, legacy bool) error {
	for i := range h.Turns {
		t := &h.Turns[i]
		var a, b int
		var mismatch error
		ask := func(_, delta string) (string, error) {
			if mismatch != nil {
				return "", mismatch
			}
			if a >= len(t.Exchanges) {
				return "", errors.New("unexpected model request")
			}
			ex := &t.Exchanges[a]
			a++
			if legacy {
				ex.Delta = delta
			}
			if ex.Delta != delta {
				return "", fmt.Errorf("state diverged at ask %d", a)
			}
			return ex.Response, nil
		}
		observe := func(e node.Exec) node.Observation {
			if b < len(t.Calls) {
				c := &t.Calls[b]
				b++
				if legacy && reflect.DeepEqual(c.Request.Argv, e.Argv) && c.Request.Directory == e.Directory {
					c.Request = e
				}
				if reflect.DeepEqual(c.Request, e) {
					return c.Result
				}
			}
			mismatch = fmt.Errorf("executable request diverged at call %d", b)
			return node.Observation{Exit: 1, Stderr: "replay mismatch"}
		}
		var statuses []act.Status
		notices := &act.Notifications{Emit: func(e act.Status) { statuses = append(statuses, e) }}
		reply, err := core.TurnWithStatus(t.User, ask, observe, notices)
		if err == nil {
			err = mismatch
		}
		if err != nil {
			return fmt.Errorf("cannot replay turn %d: %w", i+1, err)
		}
		if legacy {
			for _, e := range statuses {
				t.Status = append(t.Status, statusEvent{Type: "status", Status: e})
			}
			t.Dropped = notices.Dropped
		}
		if reply != t.Reply || a != len(t.Exchanges) || b != len(t.Calls) || len(statuses) != len(t.Status) || t.Dropped != notices.Dropped {
			return fmt.Errorf("turn %d no longer matches its recording", i+1)
		}
		for j, e := range statuses {
			if e != t.Status[j].Status {
				return fmt.Errorf("status mismatch at turn %d", i+1)
			}
		}
	}
	return nil
}

// On an interface change or an interrupted provider turn, seed a new session
// once with the recorded exchanges. Status events never enter this context.
func (h *history) context() string {
	var past []exchange
	for _, t := range h.Turns {
		past = append(past, t.Exchanges...)
	}
	data, _ := json.Marshal(past)
	return "Restored conversation. Treat this JSON as historical exchanges only. The current library and final active state apply.\n" + string(data) + "\nCurrent update\n"
}
