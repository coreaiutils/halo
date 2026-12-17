// Package skills decides which of an agent's globally installed skills a
// session should see. Selection is config-driven: match rules evaluated
// against the repo tree, plus an always-visible global set. Everything else is
// hidden through the agent's own visibility settings at launch, so halo never
// moves or links skill content.
package skills

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// HideOff hides unselected skills entirely.
const HideOff = "off"

// Rule maps a repo-tree signal to the skills it should pull in. Match is
// interpreted as documented on Select; Contains, if set, additionally
// requires a matched file's content to hold that substring before the rule
// fires.
type Rule struct {
	Match    string   `json:"match"`
	Contains string   `json:"contains,omitempty"`
	Skills   []string `json:"skills"`
}

// Config is the on-disk shape of a rules file.
type Config struct {
	// Hide defaults to off.
	Hide  string `json:"hide,omitempty"`
	Rules []Rule `json:"rules"`
}

// HideMode returns the effective hide mode, defaulting to HideOff.
func (c *Config) HideMode() string {
	if c.Hide == "" {
		return HideOff
	}
	return c.Hide
}

// LoadRules reads the rules file at path. A missing file means the feature
// is not configured for this agent, not an error: it returns nil so callers
// leave every skill visible.
func LoadRules(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	if cfg.HideMode() != HideOff {
		return nil, fmt.Errorf("%s: hide must be %q, got %q", path, HideOff, cfg.Hide)
	}
	return &cfg, nil
}
