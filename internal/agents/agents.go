// Package agents defines the canonical context and supported client.
package agents

import (
	"fmt"
	"slices"
)

// Kind identifies a supported AI client.
type Kind string

const Codex Kind = "codex"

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

// Spec describes the client executable, managed names and user skill locations.
type Spec struct {
	Kind         Kind
	Executable   string
	Managed      []string
	GlobalSkills []string
	GlobalFile   string
	RulesFile    string
}

var specs = map[Kind]Spec{
	Codex: {
		Kind:         Codex,
		Executable:   "codex",
		Managed:      CanonicalManaged,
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
func All() []Kind { return []Kind{Codex} }

// Selection expands the CLI selection codex|all.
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

// Enabled reads earlier registry formats without rewriting the registry.
// Retired clients and entries without a client list use canonical context.
func Enabled(stored []string) ([]Kind, error) {
	for _, value := range stored {
		switch value {
		case "kimi", "claude", string(Codex):
		default:
			return nil, fmt.Errorf("unsupported agent %q", value)
		}
	}
	return All(), nil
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
