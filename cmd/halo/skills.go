package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/registry"
	"github.com/alexrios/halo/internal/skills"
)

// SkillsCmd groups skill-library management subcommands. The library holds
// every migrated skill's content; the agent-specific global sets and each
// repo's rule-driven selection are symlinks into it (see skills.Reconcile).
// Every mutating verb records what it did and exposes its own `undo` child
// (e.g. `halo skills migrate undo`), scoped to reversing only that verb's
// own most recent invocation — never a different, more recent action.
type SkillsCmd struct {
	Migrate SkillsMigrateCmd `cmd:"" help:"Move an agent's global skills into the halo-managed skills library."`
	Global  SkillsGlobalCmd  `cmd:"" help:"Manage which library skills stay globally enabled for an agent."`
	List    SkillsListCmd    `cmd:"" help:"List the skills library, every global set, and per-repo selections."`
	Remove  SkillsRemoveCmd  `cmd:"" help:"Delete skills from the library entirely."`
}

type SkillsGlobalCmd struct {
	Add    SkillsGlobalAddCmd    `cmd:"" help:"Add skills to an agent's global set."`
	Remove SkillsGlobalRemoveCmd `cmd:"" help:"Remove skills from an agent's global set."`
}

func globalSkillsDir(spec agents.Spec) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	parts := append([]string{home}, spec.GlobalSkills...)
	return filepath.Join(parts...), nil
}

func libraryDir(haloHome string) string { return filepath.Join(haloHome, "skills-library") }
func agentRulesPath(haloHome string, spec agents.Spec) string {
	return filepath.Join(haloHome, spec.RulesFile)
}
func agentGlobalPath(haloHome string, spec agents.Spec) string {
	return filepath.Join(haloHome, spec.GlobalFile)
}
func lastOpPath(haloHome string) string { return filepath.Join(haloHome, "skills-lastop.json") }

func selectedAgent(value string) (agents.Kind, agents.Spec, error) {
	if value == "" {
		value = string(agents.Claude)
	}
	kind, err := agents.Parse(value)
	if err != nil {
		return "", agents.Spec{}, err
	}
	spec, err := agents.Get(kind)
	return kind, spec, err
}

// recordChange saves a new undo record for op/names, purging any leftover
// content in the library's .trash from an earlier `skills remove` first:
// once a different operation overwrites the undo record, that trashed
// content becomes unreachable via undo and shouldn't linger forever. A
// no-op change (names empty, e.g. `global add` on already-global names)
// leaves whatever was previously recorded alone, since nothing happened
// here to overwrite it with. Not used by SkillsRemoveCmd, which purges as
// part of skills.Trash itself.
func recordChange(home string, op skills.Op, names []string, kind agents.Kind) error {
	if len(names) == 0 {
		return nil
	}
	if err := skills.PurgeTrash(libraryDir(home)); err != nil {
		return err
	}
	return skills.SaveLastOp(lastOpPath(home), skills.LastOp{Op: op, Names: names, Agent: string(kind)})
}

// undoHint names the scoped undo subcommand that reverses op, for error
// messages steering a user who ran the wrong verb's `undo` toward the right
// one.
func undoHint(op skills.Op) string {
	switch op {
	case skills.OpMigrate:
		return "halo skills migrate undo"
	case skills.OpGlobalAdd:
		return "halo skills global add undo"
	case skills.OpGlobalRemove:
		return "halo skills global remove undo"
	case skills.OpRemove:
		return "halo skills remove undo"
	default:
		return fmt.Sprintf("halo skills %s undo", op)
	}
}

// loadScopedLastOp loads the last-operation record and requires it to be of
// type want, so e.g. `halo skills migrate undo` only ever reverses a migrate
// — never a different, more recently recorded action — steering the caller
// to the right command instead of silently undoing the wrong thing. A nil
// record with a nil error means "nothing to undo" (already reported);
// callers should return nil in that case without further action.
func loadScopedLastOp(home string, want skills.Op) (*skills.LastOp, error) {
	lop, err := skills.LoadLastOp(lastOpPath(home))
	if err != nil {
		return nil, err
	}
	if lop == nil {
		fmt.Println("nothing to undo")
		return nil, nil
	}
	if lop.Op != want {
		return nil, fmt.Errorf("the most recent undoable action was %q, not %q; run `%s` instead", lop.Op, want, undoHint(lop.Op))
	}
	return lop, nil
}

// SkillsMigrateCmd groups the migrate verb's default action and its scoped
// undo. `halo skills migrate ...flags` runs SkillsMigrateRunCmd (the
// default child when no subcommand name is given); `halo skills migrate
// undo` runs SkillsMigrateUndoCmd.
type SkillsMigrateCmd struct {
	Run  SkillsMigrateRunCmd  `cmd:"" default:"withargs" help:"Move an agent's global skills into the halo-managed skills library."`
	Undo SkillsMigrateUndoCmd `cmd:"" help:"Reverse the most recent migrate."`
}

// SkillsMigrateRunCmd moves one agent's global skills into the shared
// library, from which they are re-projected only where selected. It follows
// the same preflight/mutate/rollback discipline as internal/store.MoveIn.
type SkillsMigrateRunCmd struct {
	DryRun bool   `name:"dry-run" help:"Show what would move without changing anything."`
	Yes    bool   `help:"Skip the confirmation prompt."`
	Agent  string `name:"agent" enum:"claude,codex,kimi" default:"claude" help:"Agent whose global skills should move."`
}

func (c *SkillsMigrateRunCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	kind, spec, err := selectedAgent(c.Agent)
	if err != nil {
		return err
	}
	src, err := globalSkillsDir(spec)
	if err != nil {
		return err
	}
	dst := libraryDir(home)

	names, err := skills.Preflight(src, dst)
	if err != nil {
		return err
	}
	if len(names) == 0 {
		fmt.Println("no skills found in", src)
		return nil
	}

	fmt.Printf("Will move %d skill(s) from %s to %s:\n", len(names), src, dst)
	for _, name := range names {
		fmt.Printf("  %s\n", name)
	}
	if c.DryRun {
		fmt.Println("(dry run — nothing moved)")
		return nil
	}
	if !c.Yes && !confirm("Proceed?") {
		fmt.Println("aborted")
		return nil
	}

	// Reuse the names already previewed and confirmed above (skills.MoveNames,
	// not skills.Migrate) rather than re-running Preflight: a second
	// Preflight here could see a src that changed since the prompt and move
	// a different set than what the user just confirmed.
	moved, err := skills.MoveNames(src, dst, names)
	if err != nil {
		return err
	}
	if err := recordChange(home, skills.OpMigrate, moved, kind); err != nil {
		return err
	}

	fmt.Printf("Moved %d skill(s) into %s\n", len(moved), dst)
	fmt.Printf("%s is now empty — 0 %s global skills set.\n", src, kind)
	fmt.Printf("Run `halo skills global add --agent %s <name>...` to restore some as always-on, or `halo skills migrate undo` to reverse.\n", kind)
	return nil
}

// SkillsMigrateUndoCmd reverses the most recent migrate — and only a
// migrate: if the most recently recorded action was something else (e.g. a
// `global add` that ran after), it refuses and names the right command to
// run instead, rather than silently undoing an unrelated action.
type SkillsMigrateUndoCmd struct{}

func (SkillsMigrateUndoCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	lop, err := loadScopedLastOp(home, skills.OpMigrate)
	if err != nil || lop == nil {
		return err
	}
	_, spec, err := selectedAgent(lop.AgentOrClaude())
	if err != nil {
		return err
	}
	dir, err := globalSkillsDir(spec)
	if err != nil {
		return err
	}
	moved, err := skills.MoveNames(libraryDir(home), dir, lop.Names)
	if err != nil {
		return err
	}
	fmt.Printf("undone: moved %s back to %s\n", strings.Join(moved, ", "), dir)
	return skills.ClearLastOp(lastOpPath(home))
}

func confirm(prompt string) bool {
	fmt.Printf("%s [y/N] ", prompt)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	line = strings.TrimSpace(strings.ToLower(line))
	return line == "y" || line == "yes"
}

// SkillsGlobalAddCmd groups the global-add verb's default action and its
// scoped undo. `halo skills global add <names>` runs SkillsGlobalAddRunCmd
// (the default child when the given args don't name a subcommand); `halo
// skills global add undo` runs SkillsGlobalAddUndoCmd.
type SkillsGlobalAddCmd struct {
	Run  SkillsGlobalAddRunCmd  `cmd:"" default:"withargs" help:"Add skills to an agent's global set."`
	Undo SkillsGlobalAddUndoCmd `cmd:"" help:"Reverse the most recent global add."`
}

type SkillsGlobalAddRunCmd struct {
	Names []string `arg:"" help:"Skill names to add to the global set."`
	Agent string   `name:"agent" enum:"claude,codex,kimi" default:"claude" help:"Agent whose global set should change."`
}

func (c *SkillsGlobalAddRunCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	kind, spec, err := selectedAgent(c.Agent)
	if err != nil {
		return err
	}
	current, next, err := applyGlobal(home, spec, func(current []string, lib string) ([]string, error) {
		for _, name := range c.Names {
			if !skills.ValidSkillName(name) {
				return nil, fmt.Errorf("invalid skill name %q", name)
			}
			fi, err := os.Lstat(filepath.Join(lib, name))
			if err != nil {
				return nil, fmt.Errorf("skill %q not found in the library", name)
			}
			if !fi.IsDir() {
				return nil, fmt.Errorf("skill %q in the library is not a directory", name)
			}
		}
		return appendUnique(current, c.Names), nil
	})
	if err != nil {
		return err
	}
	return recordChange(home, skills.OpGlobalAdd, skills.Diff(current, next), kind)
}

// SkillsGlobalAddUndoCmd reverses the most recent global add — and only a
// global add: see SkillsMigrateUndoCmd for why a mismatched last action
// refuses instead of undoing the wrong thing.
type SkillsGlobalAddUndoCmd struct{}

func (SkillsGlobalAddUndoCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	lop, err := loadScopedLastOp(home, skills.OpGlobalAdd)
	if err != nil || lop == nil {
		return err
	}
	_, spec, err := selectedAgent(lop.AgentOrClaude())
	if err != nil {
		return err
	}
	if _, _, err := applyGlobal(home, spec, func(current []string, _ string) ([]string, error) {
		return removeNames(current, lop.Names), nil
	}); err != nil {
		return err
	}
	fmt.Printf("undone: removed %s from the global set\n", strings.Join(lop.Names, ", "))
	return skills.ClearLastOp(lastOpPath(home))
}

// SkillsGlobalRemoveCmd groups the global-remove verb's default action and
// its scoped undo, mirroring SkillsGlobalAddCmd.
type SkillsGlobalRemoveCmd struct {
	Run  SkillsGlobalRemoveRunCmd  `cmd:"" default:"withargs" help:"Remove skills from an agent's global set."`
	Undo SkillsGlobalRemoveUndoCmd `cmd:"" help:"Reverse the most recent global remove."`
}

type SkillsGlobalRemoveRunCmd struct {
	Names []string `arg:"" help:"Skill names to remove from the global set."`
	Agent string   `name:"agent" enum:"claude,codex,kimi" default:"claude" help:"Agent whose global set should change."`
}

func (c *SkillsGlobalRemoveRunCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	kind, spec, err := selectedAgent(c.Agent)
	if err != nil {
		return err
	}
	current, next, err := applyGlobal(home, spec, func(current []string, _ string) ([]string, error) {
		return removeNames(current, c.Names), nil
	})
	if err != nil {
		return err
	}
	return recordChange(home, skills.OpGlobalRemove, skills.Diff(next, current), kind)
}

// SkillsGlobalRemoveUndoCmd reverses the most recent global remove — and
// only a global remove: see SkillsMigrateUndoCmd for why a mismatched last
// action refuses instead of undoing the wrong thing.
type SkillsGlobalRemoveUndoCmd struct{}

func (SkillsGlobalRemoveUndoCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	lop, err := loadScopedLastOp(home, skills.OpGlobalRemove)
	if err != nil || lop == nil {
		return err
	}
	_, spec, err := selectedAgent(lop.AgentOrClaude())
	if err != nil {
		return err
	}
	if _, _, err := applyGlobal(home, spec, func(current []string, lib string) ([]string, error) {
		for _, name := range lop.Names {
			if _, err := os.Lstat(filepath.Join(lib, name)); err != nil {
				return nil, fmt.Errorf("skill %q no longer in the library; cannot restore it to the global set", name)
			}
		}
		return appendUnique(current, lop.Names), nil
	}); err != nil {
		return err
	}
	fmt.Printf("undone: restored %s to the global set\n", strings.Join(lop.Names, ", "))
	return skills.ClearLastOp(lastOpPath(home))
}

// SkillsRemoveCmd groups the remove verb's default action and its scoped
// undo, mirroring SkillsGlobalAddCmd.
type SkillsRemoveCmd struct {
	Run  SkillsRemoveRunCmd  `cmd:"" default:"withargs" help:"Delete skills from the library entirely."`
	Undo SkillsRemoveUndoCmd `cmd:"" help:"Reverse the most recent remove."`
}

// SkillsRemoveRunCmd removes skills from the shared library, distinct from
// `skills global remove`, which changes only one agent's projection. Content
// moves into .trash so `halo skills remove undo` can bring it back.
type SkillsRemoveRunCmd struct {
	Names []string `arg:"" help:"Skill names to delete from the library."`
	Force bool     `help:"Also remove from either agent's global set instead of refusing."`
}

func (c *SkillsRemoveRunCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	lib := libraryDir(home)
	wasGlobal := make(map[string][]string)
	globalSets := make(map[agents.Kind][]string)
	for _, kind := range agents.All() {
		spec, _ := agents.Get(kind)
		global, err := skills.LoadGlobal(agentGlobalPath(home, spec))
		if err != nil {
			return err
		}
		globalSets[kind] = global
		for _, name := range c.Names {
			if slices.Contains(global, name) {
				wasGlobal[string(kind)] = append(wasGlobal[string(kind)], name)
			}
		}
	}
	if len(wasGlobal) > 0 && !c.Force {
		var locations []string
		for _, kind := range agents.All() {
			if names := wasGlobal[string(kind)]; len(names) > 0 {
				locations = append(locations, fmt.Sprintf("%s in the %s global set", strings.Join(names, ", "), kind))
			}
		}
		return fmt.Errorf("%s; run `halo skills global remove --agent <agent>` first or pass --force", strings.Join(locations, "; "))
	}

	// Unlink from every global set before trashing the library content, so no
	// agent is left with a dangling halo-managed symlink.
	var changed []agents.Kind
	for _, kind := range agents.All() {
		inGlobal := wasGlobal[string(kind)]
		if len(inGlobal) == 0 {
			continue
		}
		spec, _ := agents.Get(kind)
		next := removeNames(globalSets[kind], inGlobal)
		if err := skills.SaveGlobal(agentGlobalPath(home, spec), next); err != nil {
			rollbackGlobals(home, lib, globalSets, changed)
			return err
		}
		changed = append(changed, kind)
		dir, err := globalSkillsDir(spec)
		if err != nil {
			rollbackGlobals(home, lib, globalSets, changed)
			return err
		}
		if err := skills.Reconcile(dir, lib, next); err != nil {
			fmt.Fprintf(os.Stderr, "halo: skills (%s): %v\n", kind, err)
		}
	}

	if err := skills.Trash(lib, c.Names); err != nil {
		rollbackGlobals(home, lib, globalSets, changed)
		return err
	}
	// skills.Trash already purges any earlier .trash content before moving
	// these names in, so this record can be saved directly: no separate
	// recordChange purge needed (that would wipe the trash just written).
	if err := skills.SaveLastOp(lastOpPath(home), skills.LastOp{
		Op:               skills.OpRemove,
		Names:            c.Names,
		WasGlobalByAgent: wasGlobal,
	}); err != nil {
		return err
	}

	for _, kind := range agents.All() {
		spec, _ := agents.Get(kind)
		rules, err := skills.LoadRules(agentRulesPath(home, spec))
		if err != nil {
			return err
		}
		for _, name := range c.Names {
			if refs := skills.ReferencingRules(rules, name); len(refs) > 0 {
				fmt.Printf("warning: %q is still referenced by %d rule(s) in %s; edit it to avoid a dangling selection\n", name, len(refs), spec.RulesFile)
			}
		}
	}

	fmt.Printf("removed %s from the library\n", strings.Join(c.Names, ", "))
	return nil
}

func rollbackGlobals(home, lib string, originals map[agents.Kind][]string, changed []agents.Kind) {
	for _, kind := range changed {
		spec, _ := agents.Get(kind)
		_ = skills.SaveGlobal(agentGlobalPath(home, spec), originals[kind])
		if dir, err := globalSkillsDir(spec); err == nil {
			_ = skills.Reconcile(dir, lib, originals[kind])
		}
	}
}

// SkillsRemoveUndoCmd reverses the most recent remove — and only a remove:
// see SkillsMigrateUndoCmd for why a mismatched last action refuses instead
// of undoing the wrong thing.
type SkillsRemoveUndoCmd struct{}

func (SkillsRemoveUndoCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	lop, err := loadScopedLastOp(home, skills.OpRemove)
	if err != nil || lop == nil {
		return err
	}
	lib := libraryDir(home)
	restored, err := skills.Restore(lib)
	if err != nil {
		return err
	}
	wasGlobal := lop.GlobalMemberships()
	for _, kind := range agents.All() {
		names := wasGlobal[string(kind)]
		if len(names) == 0 {
			continue
		}
		spec, _ := agents.Get(kind)
		if _, _, err := applyGlobal(home, spec, func(current []string, _ string) ([]string, error) {
			return appendUnique(current, names), nil
		}); err != nil {
			return err
		}
	}
	fmt.Printf("undone: restored %s to the library\n", strings.Join(restored, ", "))
	return skills.ClearLastOp(lastOpPath(home))
}

// applyGlobal loads an agent's global set, applies mutate, saves it, and
// re-reconciles that agent's global skills directory immediately.
// Returns the before/after sets so a caller can decide what (if anything)
// to record for undo — applyGlobal itself never records, so `halo skills
// undo` can reuse it to reverse a prior change without touching the undo
// record it's in the middle of consuming.
func applyGlobal(home string, spec agents.Spec, mutate func(current []string, lib string) ([]string, error)) (current, next []string, err error) {
	lib := libraryDir(home)
	gp := agentGlobalPath(home, spec)

	current, err = skills.LoadGlobal(gp)
	if err != nil {
		return nil, nil, err
	}
	next, err = mutate(current, lib)
	if err != nil {
		return nil, nil, err
	}
	if err := skills.SaveGlobal(gp, next); err != nil {
		return nil, nil, err
	}
	dir, err := globalSkillsDir(spec)
	if err != nil {
		return nil, nil, err
	}
	if err := skills.Reconcile(dir, lib, next); err != nil {
		return nil, nil, err
	}
	fmt.Printf("%s global skills: %s\n", spec.Kind, strings.Join(next, ", "))
	return current, next, nil
}

func appendUnique(current, add []string) []string {
	seen := make(map[string]bool, len(current))
	for _, n := range current {
		seen[n] = true
	}
	out := append([]string{}, current...)
	for _, n := range add {
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	return out
}

func removeNames(current, remove []string) []string {
	drop := make(map[string]bool, len(remove))
	for _, n := range remove {
		drop[n] = true
	}
	var out []string
	for _, n := range current {
		if !drop[n] {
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
	lib := libraryDir(home)

	names, err := skills.ListSkills(lib)
	if err != nil {
		return err
	}
	fmt.Printf("Library (%s):\n", lib)
	if len(names) == 0 {
		fmt.Println("  (empty — run `halo skills migrate`)")
	}
	for _, name := range names {
		fmt.Printf("  %s\n", name)
	}

	for _, kind := range agents.All() {
		spec, _ := agents.Get(kind)
		global, err := skills.LoadGlobal(agentGlobalPath(home, spec))
		if err != nil {
			return err
		}
		dir, err := globalSkillsDir(spec)
		if err != nil {
			return err
		}
		fmt.Printf("\n%s global (symlinked into %s):\n", kind, dir)
		if len(global) == 0 {
			fmt.Println("  (none)")
		}
		for _, name := range global {
			fmt.Printf("  %s%s\n", name, missingNote(name, names))
		}
	}

	ctx, err := load()
	if err != nil {
		fmt.Println("\n(not inside a repo managed by `halo init`; skipping per-project selection)")
		return nil
	}
	enabled, err := entryAgents(ctx.entry)
	if err != nil {
		return err
	}
	for _, kind := range enabled {
		spec, _ := agents.Get(kind)
		rules, err := skills.LoadRules(agentRulesPath(home, spec))
		if err != nil {
			return err
		}
		fired, err := skills.Explain(ctx.repo, rules)
		if err != nil {
			return err
		}
		fmt.Printf("\n%s selected for %s:\n", kind, ctx.repo)
		if len(fired) == 0 {
			fmt.Println("  (none)")
		}
		seen := make(map[string]bool)
		for _, r := range fired {
			for _, name := range r.Skills {
				if seen[name] {
					continue
				}
				seen[name] = true
				fmt.Printf("  %s%s  (matched %q)\n", name, missingNote(name, names), r.Match)
			}
		}
	}
	return nil
}

// missingNote flags a selected skill name that isn't in the library, so a
// typo or a not-yet-migrated skill shows up in `halo skills list` instead of
// silently doing nothing at Reconcile time.
func missingNote(name string, libraryNames []string) string {
	if slices.Contains(libraryNames, name) {
		return ""
	}
	return "  [missing from library]"
}
