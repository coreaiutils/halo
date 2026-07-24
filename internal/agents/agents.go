// Package agents defines the AI clients halo can project context for.
package agents

import (
	"fmt"
	"slices"
)

// Kind identifies a supported AI client.
type Kind string

const (
	Claude Kind = "claude"
	Codex  Kind = "codex"
	Kimi   Kind = "kimi"
)

// Spec describes one client's executable and repo-local context surface.
type Spec struct {
	Kind          Kind
	Executable    string
	Managed       []string
	ScaffoldName  string
	Scaffold      string
	ProjectSkills string
	GlobalSkills  []string
	GlobalFile    string
	RulesFile     string
}

var specs = map[Kind]Spec{
	Claude: {
		Kind:          Claude,
		Executable:    "claude",
		Managed:       []string{"CLAUDE.md", ".claude"},
		ScaffoldName:  "CLAUDE.md",
		ProjectSkills: ".claude/skills",
		GlobalSkills:  []string{".claude", "skills"},
		GlobalFile:    "skills-global.json",
		RulesFile:     "skills-rules.json",
		Scaffold: `<!-- Managed by halo. This file lives in ~/.halo/store, never in the repo. -->
# Project context

Write repo-specific guidance for Claude here.
`,
	},
	Codex: {
		Kind:          Codex,
		Executable:    "codex",
		Managed:       []string{"AGENTS.md", "AGENTS.override.md", ".agents"},
		ScaffoldName:  "AGENTS.md",
		ProjectSkills: ".agents/skills",
		GlobalSkills:  []string{".agents", "skills"},
		GlobalFile:    "skills-global-codex.json",
		RulesFile:     "skills-rules-codex.json",
		Scaffold: `<!-- Managed by halo. This file lives in ~/.halo/store, never in the repo. -->
# Project instructions

Write repo-specific guidance for Codex here.
`,
	},
	Kimi: {
		Kind:          Kimi,
		Executable:    "kimi",
		Managed:       []string{"AGENTS.md", ".kimi"},
		ScaffoldName:  "AGENTS.md",
		ProjectSkills: ".kimi/skills",
		GlobalSkills:  []string{".kimi", "skills"},
		GlobalFile:    "skills-global-kimi.json",
		RulesFile:     "skills-rules-kimi.json",
		Scaffold: `<!-- Managed by halo. This file lives in ~/.halo/store, never in the repo. -->
# Project instructions

Write repo-specific guidance for Kimi here.
`,
	},
}

// Get returns the definition for kind.
func Get(kind Kind) (Spec, error) {
	spec, ok := specs[kind]
	if !ok {
		return Spec{}, fmt.Errorf("unsupported agent %q", kind)
	}
	return spec, nil
}

// Parse parses a single concrete agent kind.
func Parse(value string) (Kind, error) {
	kind := Kind(value)
	if _, err := Get(kind); err != nil {
		return "", err
	}
	return kind, nil
}

// All returns every supported agent in stable order.
func All() []Kind { return []Kind{Claude, Codex, Kimi} }

// Selection expands the CLI selection claude|codex|kimi|all.
func Selection(value string) ([]Kind, error) {
	if value == "all" {
		return All(), nil
	}
	kind, err := Parse(value)
	if err != nil {
		return nil, err
	}
	return []Kind{kind}, nil
}

// Enabled decodes registry agent state. Missing state predates multi-agent
// support and therefore means Claude-only.
func Enabled(stored []string) ([]Kind, error) {
	if len(stored) == 0 {
		return []Kind{Claude}, nil
	}
	out := make([]Kind, 0, len(stored))
	for _, value := range stored {
		kind, err := Parse(value)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, kind) {
			out = append(out, kind)
		}
	}
	return out, nil
}

// Merge returns the existing set plus additions in stable order.
func Merge(existing, additions []Kind) []Kind {
	var out []Kind
	for _, kind := range All() {
		if slices.Contains(existing, kind) || slices.Contains(additions, kind) {
			out = append(out, kind)
		}
	}
	return out
}

// Contains reports whether kinds includes kind.
func Contains(kinds []Kind, kind Kind) bool {
	return slices.Contains(kinds, kind)
}

// Strings converts kinds to their registry/CLI representation.
func Strings(kinds []Kind) []string {
	out := make([]string, len(kinds))
	for i, kind := range kinds {
		out[i] = string(kind)
	}
	return out
}

// Managed returns the de-duplicated top-level managed names for kinds.
func Managed(kinds []Kind) ([]string, error) {
	var out []string
	for _, kind := range kinds {
		spec, err := Get(kind)
		if err != nil {
			return nil, err
		}
		for _, name := range spec.Managed {
			if !slices.Contains(out, name) {
				out = append(out, name)
			}
		}
	}
	return out, nil
}
