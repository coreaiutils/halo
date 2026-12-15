package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/registry"
	"github.com/alexrios/halo/internal/skills"
)

// SkillsCmd groups per-agent skill visibility subcommands. Skills stay where
// the agent (or another installer) put them; halo only decides, at launch,
// which ones a session sees (see skillArgs).
type SkillsCmd struct {
	Global SkillsGlobalCmd `cmd:"" help:"Manage which skills stay visible in every repo for an agent."`
	List   SkillsListCmd   `cmd:"" help:"List each agent's skills, global set, and this repo's selection."`
}

type SkillsGlobalCmd struct {
	Add    SkillsGlobalAddCmd    `cmd:"" help:"Add skills to an agent's global set."`
	Remove SkillsGlobalRemoveCmd `cmd:"" help:"Remove skills from an agent's global set."`
}

func agentRulesPath(haloHome string, spec agents.Spec) string {
	return filepath.Join(haloHome, spec.RulesFile)
}
func agentGlobalPath(haloHome string, spec agents.Spec) string {
	return filepath.Join(haloHome, spec.GlobalFile)
}

// globalSkillDirs returns the absolute dirs spec's agent loads user skills
// from. These are the agent's real directories and don't follow HALO_HOME.
func globalSkillDirs(spec agents.Spec) ([]string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	dirs := make([]string, len(spec.GlobalSkills))
	for i, rel := range spec.GlobalSkills {
		dirs[i] = filepath.Join(home, rel)
	}
	return dirs, nil
}

func discoverSkills(spec agents.Spec) ([]skills.Skill, error) {
	dirs, err := globalSkillDirs(spec)
	if err != nil {
		return nil, err
	}
	return skills.Discover(dirs...)
}

// skillAgents returns the agents halo manages skills for.
func skillAgents() []agents.Spec {
	var out []agents.Spec
	for _, kind := range agents.All() {
		if spec, _ := agents.Get(kind); len(spec.GlobalSkills) > 0 {
			out = append(out, spec)
		}
	}
	return out
}

func selectedAgent(value string) (agents.Spec, error) {
	kind, err := agents.Parse(value)
	if err != nil {
		return agents.Spec{}, err
	}
	return agents.Get(kind)
}

type SkillsGlobalAddCmd struct {
	Names []string `arg:"" help:"Skill names to add to the global set."`
	Agent string   `name:"agent" enum:"claude,codex" default:"claude" help:"Agent whose global set should change."`
}

func (c *SkillsGlobalAddCmd) Run() error {
	spec, err := selectedAgent(c.Agent)
	if err != nil {
		return err
	}
	all, err := discoverSkills(spec)
	if err != nil {
		return err
	}
	for _, name := range c.Names {
		if !slices.Contains(skills.Names(all), name) {
			return fmt.Errorf("%s has no skill named %q", spec.Kind, name)
		}
	}
	return updateGlobal(spec, func(current []string) []string { return appendUnique(current, c.Names) })
}

type SkillsGlobalRemoveCmd struct {
	Names []string `arg:"" help:"Skill names to remove from the global set."`
	Agent string   `name:"agent" enum:"claude,codex" default:"claude" help:"Agent whose global set should change."`
}

func (c *SkillsGlobalRemoveCmd) Run() error {
	spec, err := selectedAgent(c.Agent)
	if err != nil {
		return err
	}
	return updateGlobal(spec, func(current []string) []string { return removeNames(current, c.Names) })
}

// updateGlobal loads an agent's global set, applies mutate, and saves it. The
// change takes effect at the agent's next halo launch.
func updateGlobal(spec agents.Spec, mutate func(current []string) []string) error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	path := agentGlobalPath(home, spec)
	current, err := skills.LoadGlobal(path)
	if err != nil {
		return err
	}
	next := mutate(current)
	if err := skills.SaveGlobal(path, next); err != nil {
		return err
	}
	fmt.Printf("%s global skills: %s\n", spec.Kind, strings.Join(next, ", "))
	return nil
}

func appendUnique(current, add []string) []string {
	out := append([]string{}, current...)
	for _, n := range add {
		if !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func removeNames(current, remove []string) []string {
	var out []string
	for _, n := range current {
		if !slices.Contains(remove, n) {
			out = append(out, n)
		}
	}
	return out
}

type SkillsListCmd struct{}

func (SkillsListCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	ctx, ctxErr := load()
	var enabled []agents.Kind
	if ctxErr == nil {
		if enabled, err = entryAgents(ctx.entry); err != nil {
			return err
		}
	}

	for i, spec := range skillAgents() {
		if i > 0 {
			fmt.Println()
		}
		all, err := discoverSkills(spec)
		if err != nil {
			return err
		}
		names := skills.Names(all)
		dirs, _ := globalSkillDirs(spec)
		fmt.Printf("%s: %d skill(s) in %s\n", spec.Kind, len(all), strings.Join(dirs, ", "))

		cfg, err := skills.LoadRules(agentRulesPath(home, spec))
		if err != nil {
			return err
		}
		if cfg == nil {
			fmt.Printf("  no %s: every skill visible\n", spec.RulesFile)
			continue
		}

		global, err := skills.LoadGlobal(agentGlobalPath(home, spec))
		if err != nil {
			return err
		}
		fmt.Println("  global:")
		if len(global) == 0 {
			fmt.Println("    (none)")
		}
		for _, name := range global {
			fmt.Printf("    %s%s\n", name, missingNote(name, names))
		}

		if ctxErr != nil || !agents.Contains(enabled, spec.Kind) {
			continue
		}
		fired, err := skills.Explain(ctx.repo, cfg.Rules)
		if err != nil {
			return err
		}
		fmt.Printf("  selected for %s:\n", ctx.repo)
		if len(fired) == 0 {
			fmt.Println("    (none)")
		}
		var selected []string
		for _, r := range fired {
			for _, name := range r.Skills {
				if slices.Contains(selected, name) {
					continue
				}
				selected = append(selected, name)
				fmt.Printf("    %s%s  (matched %q)\n", name, missingNote(name, names), r.Match)
			}
		}
		_, hidden := skills.Partition(all, append(global, selected...))
		fmt.Printf("  hidden (%s): %d of %d\n", cfg.HideMode(), len(hidden), len(all))
	}
	if ctxErr != nil {
		fmt.Println("\n(not inside a repo managed by `halo init`; skipping per-repo selection)")
	}
	return nil
}

// missingNote flags a configured skill name the agent doesn't have, so a typo
// shows up in `halo skills list` instead of silently selecting nothing.
func missingNote(name string, available []string) string {
	if slices.Contains(available, name) {
		return ""
	}
	return "  [not installed]"
}
