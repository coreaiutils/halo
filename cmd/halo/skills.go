package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alexrios/halo/internal/registry"
	"github.com/alexrios/halo/internal/skills"
)

// SkillsCmd groups skill-library management subcommands. The library holds
// every migrated skill's content; the global set and each repo's rule-driven
// selection are just symlinks into it (see internal/skills.Reconcile). Every
// mutating subcommand records what it did so `halo skills undo` can reverse
// the single most recent one.
type SkillsCmd struct {
	Migrate SkillsMigrateCmd `cmd:"" help:"Move ~/.claude/skills into the halo-managed skills library."`
	Global  SkillsGlobalCmd  `cmd:"" help:"Manage which library skills stay symlinked into ~/.claude/skills."`
	List    SkillsListCmd    `cmd:"" help:"List the skills library, global set, and (inside a repo) what's selected."`
	Remove  SkillsRemoveCmd  `cmd:"" help:"Delete skills from the library entirely."`
	Undo    SkillsUndoCmd    `cmd:"" help:"Reverse the most recent migrate/global add/global remove/remove."`
}

type SkillsGlobalCmd struct {
	Add    SkillsGlobalAddCmd    `cmd:"" help:"Add skills to the global set (symlinked into ~/.claude/skills)."`
	Remove SkillsGlobalRemoveCmd `cmd:"" help:"Remove skills from the global set."`
}

// claudeSkillsDir returns Claude Code's real, global skills directory. It is
// independent of HALO_HOME: it belongs to Claude Code, not halo.
func claudeSkillsDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude", "skills"), nil
}

func libraryDir(haloHome string) string { return filepath.Join(haloHome, "skills-library") }
func rulesPath(haloHome string) string  { return filepath.Join(haloHome, "skills-rules.json") }
func globalPath(haloHome string) string { return filepath.Join(haloHome, "skills-global.json") }
func lastOpPath(haloHome string) string { return filepath.Join(haloHome, "skills-lastop.json") }

// recordChange saves a new undo record for op/names, purging any leftover
// content in the library's .trash from an earlier `skills remove` first:
// once a different operation overwrites the undo record, that trashed
// content becomes unreachable via undo and shouldn't linger forever. A
// no-op change (names empty, e.g. `global add` on already-global names)
// leaves whatever was previously recorded alone, since nothing happened
// here to overwrite it with. Not used by SkillsRemoveCmd, which purges as
// part of skills.Trash itself.
func recordChange(home string, op skills.Op, names []string) error {
	if len(names) == 0 {
		return nil
	}
	if err := skills.PurgeTrash(libraryDir(home)); err != nil {
		return err
	}
	return skills.SaveLastOp(lastOpPath(home), skills.LastOp{Op: op, Names: names})
}

// SkillsMigrateCmd is a one-time, explicit move of every skill out of
// ~/.claude/skills (which Claude Code always loads) into the halo-managed
// library, from which they're re-projected only where selected. It follows
// the same preflight/mutate/rollback discipline as internal/store.MoveIn.
type SkillsMigrateCmd struct {
	DryRun bool `name:"dry-run" help:"Show what would move without changing anything."`
	Yes    bool `help:"Skip the confirmation prompt."`
}

func (c *SkillsMigrateCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	src, err := claudeSkillsDir()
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
	if err := recordChange(home, skills.OpMigrate, moved); err != nil {
		return err
	}

	fmt.Printf("Moved %d skill(s) into %s\n", len(moved), dst)
	fmt.Println("~/.claude/skills is now empty — 0 global skills set.")
	fmt.Println("Run `halo skills global add <name>...` to restore some as always-on, or `halo skills undo` to reverse.")
	return nil
}

func confirm(prompt string) bool {
	fmt.Printf("%s [y/N] ", prompt)
	line, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	line = strings.TrimSpace(strings.ToLower(line))
	return line == "y" || line == "yes"
}

type SkillsGlobalAddCmd struct {
	Names []string `arg:"" help:"Skill names to add to the global set."`
}

func (c *SkillsGlobalAddCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	current, next, err := applyGlobal(home, func(current []string, lib string) ([]string, error) {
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
	return recordChange(home, skills.OpGlobalAdd, skills.Diff(current, next))
}

type SkillsGlobalRemoveCmd struct {
	Names []string `arg:"" help:"Skill names to remove from the global set."`
}

func (c *SkillsGlobalRemoveCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	current, next, err := applyGlobal(home, func(current []string, _ string) ([]string, error) {
		return removeNames(current, c.Names), nil
	})
	if err != nil {
		return err
	}
	return recordChange(home, skills.OpGlobalRemove, skills.Diff(next, current))
}

// SkillsRemoveCmd deletes skills from the library entirely — distinct from
// `skills global remove`, which only stops symlinking a skill into
// ~/.claude/skills while leaving its content in the library. The content
// isn't deleted outright: it moves into the library's hidden .trash via
// skills.Trash, so `halo skills undo` can bring it back.
type SkillsRemoveCmd struct {
	Names []string `arg:"" help:"Skill names to delete from the library."`
	Force bool     `help:"Also remove from the global set if present there, instead of refusing."`
}

func (c *SkillsRemoveCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	lib := libraryDir(home)
	gp := globalPath(home)

	global, err := skills.LoadGlobal(gp)
	if err != nil {
		return err
	}
	var inGlobal []string
	for _, name := range c.Names {
		if slices.Contains(global, name) {
			inGlobal = append(inGlobal, name)
		}
	}
	if len(inGlobal) > 0 && !c.Force {
		return fmt.Errorf("%s in the global set; run `halo skills global remove` first or pass --force", strings.Join(inGlobal, ", "))
	}

	// Unlink from the global set before trashing the library content, so
	// Reconcile removes the symlink cleanly instead of leaving it dangling.
	if len(inGlobal) > 0 {
		next := removeNames(global, inGlobal)
		if err := skills.SaveGlobal(gp, next); err != nil {
			return err
		}
		dir, err := claudeSkillsDir()
		if err != nil {
			return err
		}
		// Reconcile unlinks the just-removed names' symlinks regardless of
		// whether some other, unrelated global-set entry also fails to
		// resolve (e.g. a pre-existing dangling name `halo doctor` would
		// already flag) — that's not a reason to abort before the library
		// content itself is trashed below, so it's a warning, not a
		// returned error.
		if err := skills.Reconcile(dir, lib, next); err != nil {
			fmt.Fprintf(os.Stderr, "halo: skills: %v\n", err)
		}
	}

	if err := skills.Trash(lib, c.Names); err != nil {
		return err
	}
	// skills.Trash already purges any earlier .trash content before moving
	// these names in, so this record can be saved directly: no separate
	// recordChange purge needed (that would wipe the trash just written).
	if err := skills.SaveLastOp(lastOpPath(home), skills.LastOp{Op: skills.OpRemove, Names: c.Names, WasGlobal: inGlobal}); err != nil {
		return err
	}

	rules, err := skills.LoadRules(rulesPath(home))
	if err != nil {
		return err
	}
	for _, name := range c.Names {
		if refs := skills.ReferencingRules(rules, name); len(refs) > 0 {
			fmt.Printf("warning: %q is still referenced by %d rule(s) in skills-rules.json; edit it to avoid a dangling selection\n", name, len(refs))
		}
	}

	fmt.Printf("removed %s from the library\n", strings.Join(c.Names, ", "))
	return nil
}

// SkillsUndoCmd reverses the single most recent mutating skills command, as
// recorded by recordChange / SkillsRemoveCmd. It supports only one step
// back: every mutating command overwrites the record on success, so undo
// clears it once reversed and a second undo has nothing to do.
type SkillsUndoCmd struct{}

func (SkillsUndoCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	lop, err := skills.LoadLastOp(lastOpPath(home))
	if err != nil {
		return err
	}
	if lop == nil {
		fmt.Println("nothing to undo")
		return nil
	}
	lib := libraryDir(home)

	switch lop.Op {
	case skills.OpMigrate:
		dir, err := claudeSkillsDir()
		if err != nil {
			return err
		}
		moved, err := skills.MoveNames(lib, dir, lop.Names)
		if err != nil {
			return err
		}
		fmt.Printf("undone: moved %s back to %s\n", strings.Join(moved, ", "), dir)

	case skills.OpGlobalAdd:
		if _, _, err := applyGlobal(home, func(current []string, _ string) ([]string, error) {
			return removeNames(current, lop.Names), nil
		}); err != nil {
			return err
		}
		fmt.Printf("undone: removed %s from the global set\n", strings.Join(lop.Names, ", "))

	case skills.OpGlobalRemove:
		if _, _, err := applyGlobal(home, func(current []string, lib string) ([]string, error) {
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

	case skills.OpRemove:
		restored, err := skills.Restore(lib)
		if err != nil {
			return err
		}
		if len(lop.WasGlobal) > 0 {
			if _, _, err := applyGlobal(home, func(current []string, _ string) ([]string, error) {
				return appendUnique(current, lop.WasGlobal), nil
			}); err != nil {
				return err
			}
		}
		fmt.Printf("undone: restored %s to the library\n", strings.Join(restored, ", "))

	default:
		return fmt.Errorf("unrecognized recorded operation %q", lop.Op)
	}

	return skills.ClearLastOp(lastOpPath(home))
}

// applyGlobal loads the global set, applies mutate, saves it, and
// re-reconciles ~/.claude/skills so the change takes effect immediately.
// Returns the before/after sets so a caller can decide what (if anything)
// to record for undo — applyGlobal itself never records, so `halo skills
// undo` can reuse it to reverse a prior change without touching the undo
// record it's in the middle of consuming.
func applyGlobal(home string, mutate func(current []string, lib string) ([]string, error)) (current, next []string, err error) {
	lib := libraryDir(home)
	gp := globalPath(home)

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
	dir, err := claudeSkillsDir()
	if err != nil {
		return nil, nil, err
	}
	if err := skills.Reconcile(dir, lib, next); err != nil {
		return nil, nil, err
	}
	fmt.Printf("global skills: %s\n", strings.Join(next, ", "))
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

	global, err := skills.LoadGlobal(globalPath(home))
	if err != nil {
		return err
	}
	fmt.Println("\nGlobal (symlinked into ~/.claude/skills):")
	if len(global) == 0 {
		fmt.Println("  (none)")
	}
	for _, name := range global {
		fmt.Printf("  %s%s\n", name, missingNote(name, names))
	}

	ctx, err := load()
	if err != nil {
		fmt.Println("\n(not inside a repo managed by `halo init`; skipping per-project selection)")
		return nil
	}
	rules, err := skills.LoadRules(rulesPath(home))
	if err != nil {
		return err
	}
	fired, err := skills.Explain(ctx.repo, rules)
	if err != nil {
		return err
	}
	fmt.Printf("\nSelected for %s:\n", ctx.repo)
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
