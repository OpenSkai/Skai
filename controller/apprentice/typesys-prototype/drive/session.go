package drive

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// ClaudeSession sends append-only turns with the same tool-free CLI settings
// as ClaudeModel. The caller supplies an empty working directory per session.
type ClaudeSession struct {
	Model      *ClaudeModel
	Dir        string
	id, system string
}

func (s *ClaudeSession) Ask(ctx context.Context, system, delta string) (string, error) {
	if s.id != "" && s.system != system {
		return "", fmt.Errorf("system prompt changed during session")
	}
	env, err := environment(os.Environ())
	if err != nil {
		return "", err
	}
	args := s.Model.sessionArgs(system, s.id)
	// Use stdin. A delta may exceed argv limits.
	cmd := exec.CommandContext(ctx, s.Model.Program, args...)
	cmd.Dir = s.Dir
	cmd.Env = env
	cmd.Stdin = strings.NewReader(delta)
	data, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("claude turn: %w", err)
	}
	var res struct {
		ID     string `json:"session_id"`
		Result string `json:"result"`
		Failed bool   `json:"is_error"`
		Stop   string `json:"stop_reason"`
	}
	if err = json.Unmarshal(data, &res); err != nil {
		return "", err
	}
	if res.ID == "" || (s.id != "" && s.id != res.ID) {
		return "", fmt.Errorf("missing or changed session id")
	}
	if res.Failed || res.Stop == "refusal" || res.Result == "" {
		return "", fmt.Errorf("claude returned no usable reply")
	}
	s.id, s.system = res.ID, system
	return res.Result, nil
}

// Resume binds a previously committed provider session to the same prefix.
// The caller must also restore the provider's original working directory.
func (s *ClaudeSession) Resume(id, system string) { s.id, s.system = id, system }
func (s *ClaudeSession) ID() string               { return s.id }
