package skills

import (
	"encoding/json"
	"strings"
)

// ClaudeSettings renders a Claude Code settings file whose skillOverrides
// turn every shown skill on and apply mode to every hidden one. Passed with
// `claude --settings`, it merges per key with the user's and the project's own
// skillOverrides and wins on the keys it sets.
func ClaudeSettings(shown, hidden []Skill, mode string) ([]byte, error) {
	overrides := make(map[string]string, len(shown)+len(hidden))
	for _, s := range shown {
		overrides[s.Name] = "on"
	}
	for _, s := range hidden {
		overrides[s.Name] = mode
	}
	return json.MarshalIndent(map[string]any{"skillOverrides": overrides}, "", "  ")
}

// CodexConfig renders the value of a `codex -c` override that enables every
// shown skill and disables every hidden one. Codex adds these entries to the
// user's own [[skills.config]] and lets them win on the same path, so a skill
// the user disabled globally still shows when a rule selects it.
func CodexConfig(shown, hidden []Skill) string {
	var entries []string
	for _, group := range []struct {
		skills  []Skill
		enabled string
	}{{shown, "true"}, {hidden, "false"}} {
		for _, s := range group.skills {
			// A JSON string literal is a valid TOML basic string.
			path, _ := json.Marshal(s.Path)
			entries = append(entries, "{path="+string(path)+",enabled="+group.enabled+"}")
		}
	}
	return "skills.config=[" + strings.Join(entries, ",") + "]"
}
