// Package skills selects and projects a curated subset of Claude Code skills
// into a repo, based on config-driven match rules evaluated against the repo
// tree, so the global skill list stays small while per-project relevance
// stays dynamic.
package skills

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// Rule maps a repo-tree signal to the skills it should pull in. Match is
// interpreted as documented on Select; Contains, if set, additionally
// requires a matched file's content to hold that substring before the rule
// fires.
type Rule struct {
	Match    string   `json:"match"`
	Contains string   `json:"contains,omitempty"`
	Skills   []string `json:"skills"`
}

// rulesFile is the on-disk shape of the rules file.
type rulesFile struct {
	Rules []Rule `json:"rules"`
}

// LoadRules reads the rules file at path. A missing file means the feature
// is not configured on this machine yet, not an error: it returns a nil
// slice so callers can treat "no rules" and "rules file absent" identically.
func LoadRules(path string) ([]Rule, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rf rulesFile
	if err := json.Unmarshal(data, &rf); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return rf.Rules, nil
}
