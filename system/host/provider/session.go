package provider

import (
	"context"
	"encoding/json"
	"errors"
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

func (s *ClaudeSession) exchange(ctx context.Context, system, delta string) (string, error) {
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
	data, runErr := cmd.Output()
	if ctx.Err() != nil {
		return "", fmt.Errorf("claude turn: %w", ctx.Err())
	}
	var res struct {
		Error string `json:"error"`

		ID     string `json:"session_id"`
		Result string `json:"result"`
		Failed bool   `json:"is_error"`
		Stop   string `json:"stop_reason"`
	}
	decodeErr := json.Unmarshal(data, &res)
	// The CLI can emit an error result on stdout even on a nonzero exit.
	// Classify known errors without forwarding private CLI diagnostics to chat.
	if runErr != nil || res.Failed || res.Error == "authentication_failed" {
		var exit *exec.ExitError
		detail := res.Error + " " + res.Result
		if decodeErr != nil {
			detail = string(data)
		}
		if errors.As(runErr, &exit) {
			detail += " " + string(exit.Stderr)
		}
		if authenticationFailed(detail) {
			return "", errors.New("Claude sign-in failed. Run claude auth login in Terminal, then resend your message.")
		}
		if runErr != nil {
			return "", fmt.Errorf("claude turn: %w", runErr)
		}
		return "", errors.New("Claude reported an error without a usable reply")
	}
	if decodeErr != nil {
		return "", fmt.Errorf("invalid Claude reply: %w", decodeErr)
	}
	if res.ID == "" || (s.id != "" && s.id != res.ID) {
		return "", fmt.Errorf("missing or changed session id")
	}
	if res.Stop == "refusal" || res.Result == "" {
		return "", fmt.Errorf("claude returned no usable reply")
	}
	s.id, s.system = res.ID, system
	return res.Result, nil
}

// Resume binds a previously committed provider session to the same prefix.
// The caller must also restore the provider's original working directory.
func (s *ClaudeSession) Resume(id, system string) { s.id, s.system = id, system }
func (s *ClaudeSession) ID() string               { return s.id }

func authenticationFailed(detail string) bool {
	lower := strings.ToLower(detail)
	markers := []string{
		"authentication_failed",
		"authentication_error",
		"oauth session expired",
		"oauth token has expired",
		"not logged in",
		"please run /login",
		"failed to authenticate",
	}
	for _, marker := range markers {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}
