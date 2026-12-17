package provider

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"skai/system/kernel/run"
	"strings"
	"time"
)

type Claude struct {
	Model     *ClaudeModel
	Directory string
	Paper     bool
}

// Exec is stateless between calls. Only a committed response supplies a
// session to the next call. Directory is a host-owned empty directory.
func (c Claude) Exec(ctx context.Context, x run.Execute) (run.Observation, error) {
	var o run.Observation
	if x.Operation != "model" || c.Model == nil || !filepath.IsAbs(c.Directory) {
		return o, errors.New("invalid model configuration")
	}
	if _, err := os.Stat(c.Directory); err != nil {
		return o, err
	}
	s := ClaudeSession{Model: c.Model, Dir: c.Directory}
	old := x.Conversation.Session
	delta := render(x.Value)
	if c.Paper {
		delta = paperInput(x)
	} else if old.ID != "" && old.System == x.System && old.Directory == c.Directory && old.Model == c.Model.Model && old.Effort == c.Model.Effort {
		s.Resume(old.ID, old.System)
	} else if x.Conversation.Context.Len() > 0 {
		var history strings.Builder
		for _, ex := range x.Conversation.Context.All() {
			history.WriteString(render(ex.Delta) + "\n<reply>\n" + quote(ex.Reply) + "\n</reply>\n")
		}
		delta = "Committed conversation\n" + history.String() + "Continue from here.\n" + delta
	}
	reply, err := s.exchange(ctx, x.System, delta, c.Paper)
	if err != nil {
		return o, err
	}
	o.Session = run.Session{ID: s.ID(), Directory: s.Dir, System: x.System, Model: c.Model.Model, Effort: c.Model.Effort}
	o.Outcome.Value = reply
	return o, nil
}

// Isolated creates a fresh working directory and session for one judge,
// challenger or candidate writer. No Think conversation crosses this call.
func (c Claude) Isolated(ctx context.Context, system, input string) (string, error) {
	dir, err := os.MkdirTemp("", "skai-author-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	c.Directory = dir
	turn, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	o, err := c.Exec(turn, run.Execute{Operation: "model", System: system, Value: input})
	return o.Outcome.Value, err
}
