package provider

import (
	"fmt"
	"strings"
)

type ClaudeModel struct {
	Program string // the CLI; "claude" on PATH by default
	Model   string
	Effort  string
}

func NewClaudeModel() *ClaudeModel {
	return &ClaudeModel{Program: "claude", Model: "claude-opus-5-5", Effort: "high"}
}
func (m *ClaudeModel) sessionArgs(system, session string, stream bool) []string {
	args := []string{"-p", "--model", m.Model, "--tools", "", "--disable-slash-commands",
		"--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`, "--setting-sources", "user",
		"--settings", `{"disableAllHooks":true,"switchModelsOnFlag":false}`, "--system-prompt", system}
	if stream {
		args = append(args, "--input-format", "stream-json", "--output-format", "stream-json", "--verbose")
	} else {
		args = append(args, "--output-format", "json")
	}
	if m.Effort != "" {
		args = append(args, "--effort", m.Effort)
	}
	if session != "" {
		args = append(args, "--resume", session)
	}
	return args
}
func environment(env []string) ([]string, error) {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key, value, _ := strings.Cut(entry, "=")
		switch key {
		case "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_BASE_URL",
			"CLAUDE_CODE_USE_BEDROCK", "CLAUDE_CODE_USE_VERTEX", "CLAUDE_CODE_USE_FOUNDRY":
			if value != "" {
				return nil, fmt.Errorf("the subscription-only Claude model refuses %s", key)
			}
			continue
		}
		out = append(out, entry)
	}
	return out, nil
}
