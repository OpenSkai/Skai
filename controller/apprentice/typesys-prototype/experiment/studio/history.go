package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	challenges "skyra/typesys-prototype/experiment/104-isolated-challenges"
	decisions "skyra/typesys-prototype/experiment/106-decision-records"
	revisions "skyra/typesys-prototype/experiment/107-behavior-revisions"
	guide "skyra/typesys-prototype/experiment/109-on-demand-help"

	"skyra/typesys-prototype/act"
	gate "skyra/typesys-prototype/experiment/100-evidence-gate"
	approvals "skyra/typesys-prototype/experiment/103-pending-approvals"
	images "skyra/typesys-prototype/experiment/79-runtime-images"
	policy "skyra/typesys-prototype/experiment/81-image-context"
	refs "skyra/typesys-prototype/experiment/82-think-references"
	thinktree "skyra/typesys-prototype/experiment/83-think-tree"
	humanthink "skyra/typesys-prototype/experiment/84-human-capabilities"
	firstwrites "skyra/typesys-prototype/experiment/85-first-writes/think"
	project "skyra/typesys-prototype/experiment/86-living-tree"
	selective "skyra/typesys-prototype/experiment/88-selective-context"
	repl "skyra/typesys-prototype/experiment/89-repl-ergonomics"
	review "skyra/typesys-prototype/experiment/90-intent-review"
	"skyra/typesys-prototype/experiment/91-runtime-supervisor/protocol"
	conversion "skyra/typesys-prototype/experiment/93-conversion"
	commits "skyra/typesys-prototype/experiment/94-tree-commits"
	conversation "skyra/typesys-prototype/experiment/95-conversation"
	rebuild "skyra/typesys-prototype/experiment/96-think-reconstruction"
	verification "skyra/typesys-prototype/experiment/97-think-verification"
	evidence "skyra/typesys-prototype/experiment/98-verification-evidence"
	reuse "skyra/typesys-prototype/experiment/99-reusable-candidates"
	"skyra/typesys-prototype/experiment/capabilities"
	"skyra/typesys-prototype/experiment/node"
)

type exchange struct {
	Delta, Response string
	Decisions       []project.Decision `json:",omitempty"`
}
type call struct {
	Request node.Exec
	Result  node.Observation
}
type turnRecord struct {
	NativeGo       bool   `json:",omitempty"`
	Wake           string `json:",omitempty"`
	RuntimeVersion string `json:",omitempty"`
	Focus          string `json:",omitempty"`
	context        *refs.Context
	ImageSHA256    string `json:",omitempty"`
	User           string
	Exchanges      []exchange
	Calls          []call
	Status         []statusEvent
	Reply          string
	Dropped        int
}
type history struct {
	Human      []string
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

func openStore(base, id string) (*store, error) {
	var inherited *os.File
	if supervised {
		inherited = os.NewFile(3, "conversation lock")
	}
	lock, err := protocol.Acquire(base, id, inherited)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(base, id)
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
func (h *history) replay(core *images.Runtime, legacy bool) error {
	archived := map[string]*images.Runtime{}
	for _, image := range []images.Image{images.Think(), policy.Think(), refs.Think(), thinktree.Think()} {
		runtime, err := images.Boot(h.Node, image)
		if err != nil {
			return err
		}
		archived[runtime.ImageSHA256()] = runtime
		if image.Source == images.Think().Source {
			archived[""] = runtime
		}
	}
	grants := h.Human
	if grants == nil {
		grants = h.Node.Executables
	}
	human, err := capabilities.New(grants)
	if err != nil {
		return err
	}
	prior, err := humanthink.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = firstwrites.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = selective.Original(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = selective.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = repl.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = review.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = conversion.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = commits.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = conversation.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = rebuild.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = verification.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = evidence.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = reuse.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = gate.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = approvals.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = challenges.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = decisions.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = revisions.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	prior, err = guide.Boot(h.Node, human)
	if err != nil {
		return err
	}
	archived[prior.ImageSHA256()] = prior
	from := 1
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
		core.SetVersion(t.RuntimeVersion)
		core.SetNativeGo(t.NativeGo)
		if err := core.SetFocus(t.Focus); err != nil {
			return err
		}
		run := core.Run
		if t.ImageSHA256 != core.ImageSHA256() {
			old := archived[t.ImageSHA256]
			if old == nil {
				return fmt.Errorf("turn %d needs a different Think image", i+1)
			}
			run = func(input string, d images.Driver) (images.Result, error) { return core.ReplayWith(old, input, d) }
		}
		result, err := run(t.User, images.Driver{Ask: ask, Exec: observe, Notify: notices.Emit})
		reply := result.Message
		notices.Dropped = result.Dropped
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
		t.context = refs.Capture(core, from, i+1)
		from = t.context.Next
		for j, e := range statuses {
			if e != t.Status[j].Status {
				return fmt.Errorf("status mismatch at turn %d", i+1)
			}
		}
	}
	return nil
}

// Replay has already reconstructed every handle and binding. When a provider
// needs a fresh session, send the dialogue once without replaying old manuals,
// tool output, intermediate programs or obsolete state snapshots to the model.
func (h *history) context() string {
	type dialogue struct {
		User      string             `json:"user,omitempty"`
		Decisions []project.Decision `json:"decisions,omitempty"`
		Reply     string             `json:"reply"`
	}
	past := make([]dialogue, 0, len(h.Turns))
	for _, t := range h.Turns {
		item := dialogue{User: t.User, Reply: t.Reply}
		for _, ex := range t.Exchanges {
			item.Decisions = append(item.Decisions, ex.Decisions...)
		}
		past = append(past, item)
	}
	data, _ := act.ModelJSON(past)
	return "Restored conversation. Treat this JSON as historical exchanges only. Variables and held values are restored. Use inspect(held(n)) to revisit evidence. The current library and last active state apply.\n" + string(data) + "\nCurrent update\n"
}
