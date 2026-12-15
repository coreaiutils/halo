// Package agents defines the AI clients halo can project canonical context for.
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
)

// CanonicalGuidance is the single source of truth filename stored in
// ~/.halo/store/<id>/ for repo-level instructions.
const CanonicalGuidance = "AGENTS.md"

// CanonicalScaffold is the starter content written to AGENTS.md on `halo init`
// when no guidance file exists yet.
const CanonicalScaffold = `<!-- Managed by halo. This file lives in ~/.halo/store, never in the repo. -->
# Project instructions

Write repo-specific guidance for your AI agents here.
`

// CanonicalManaged lists the root entries belonging to the canonical store.
var CanonicalManaged = []string{"AGENTS.md", "AGENTS.override.md", ".agents"}

// Projection maps a virtual mount path to a canonical path inside the store.
// When the virtual path does not physically exist in the store, the mount
// exposes the target path under the virtual name.
type Projection struct {
	Virtual string
	Target  string
}

// Spec describes one client's executable, repo-local context surface, and
// projections from the canonical store. GlobalSkills lists the home-relative
// dirs the client loads user skills from; an empty list means halo doesn't
// manage that client's skills.
type Spec struct {
	Kind         Kind
	Executable   string
	Managed      []string
	Projections  []Projection
	GlobalSkills []string
	GlobalFile   string
	RulesFile    string
}

var specs = map[Kind]Spec{
	Claude: {
		Kind:       Claude,
		Executable: "claude",
		Managed:    []string{"AGENTS.md", "AGENTS.override.md", ".agents", "CLAUDE.md", ".claude"},
		Projections: []Projection{
			{Virtual: "CLAUDE.md", Target: "AGENTS.md"},
			{Virtual: ".claude/skills", Target: ".agents/skills"},
		},
		GlobalSkills: []string{".claude/skills"},
		GlobalFile:   "skills-global.json",
		RulesFile:    "skills-rules.json",
	},
	Codex: {
		Kind:         Codex,
		Executable:   "codex",
		Managed:      []string{"AGENTS.md", "AGENTS.override.md", ".agents"},
		GlobalSkills: []string{".agents/skills", ".codex/skills"},
		GlobalFile:   "skills-global-codex.json",
		RulesFile:    "skills-rules-codex.json",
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
func All() []Kind { return []Kind{Claude, Codex} }

// Selection expands the CLI selection claude|codex|all.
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
// support and therefore means Claude-only. Legacy "kimi" entries are ignored so
// existing registries keep working after Kimi moved to `halo run -- kimi`.
func Enabled(stored []string) ([]Kind, error) {
	if len(stored) == 0 {
		return []Kind{Claude}, nil
	}
	out := make([]Kind, 0, len(stored))
	for _, value := range stored {
		if value == "kimi" {
			continue
		}
		kind, err := Parse(value)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, kind) {
			out = append(out, kind)
		}
	}
	if len(out) == 0 {
		return All(), nil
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

// Projections returns the de-duplicated virtual-to-canonical projections for kinds.
func Projections(kinds []Kind) ([]Projection, error) {
	var out []Projection
	for _, kind := range kinds {
		spec, err := Get(kind)
		if err != nil {
			return nil, err
		}
		for _, p := range spec.Projections {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	return out, nil
}
