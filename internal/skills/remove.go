package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// trashDir is the hidden holding area inside a library used by Trash and
// Restore to make `halo skills remove` reversible via `halo skills remove
// undo`.
func trashDir(libraryDir string) string { return filepath.Join(libraryDir, ".trash") }

// Trash moves each named skill directory from libraryDir into a hidden
// .trash subdirectory, so the deletion can be reversed by Restore. Every
// name is validated to exist as a library skill before anything moves, so a
// typo or missing name aborts the whole call rather than trashing a partial
// set. Any content already in .trash is purged first: it belongs to a prior
// remove that a more recent mutating command has already made unrecoverable
// (undo only ever reverses the single most recent operation).
func Trash(libraryDir string, names []string) error {
	for _, name := range names {
		if !ValidSkillName(name) {
			return fmt.Errorf("invalid skill name %q", name)
		}
		fi, err := os.Lstat(filepath.Join(libraryDir, name))
		if err != nil {
			return fmt.Errorf("skill %q not found in the library: %w", name, err)
		}
		if !fi.IsDir() {
			return fmt.Errorf("skill %q in the library is not a directory", name)
		}
	}
	if err := PurgeTrash(libraryDir); err != nil {
		return err
	}
	trash := trashDir(libraryDir)
	if err := os.MkdirAll(trash, 0o755); err != nil {
		return err
	}
	for _, name := range names {
		if err := os.Rename(filepath.Join(libraryDir, name), filepath.Join(trash, name)); err != nil {
			return fmt.Errorf("trash skill %q: %w", name, err)
		}
	}
	return nil
}

// Restore moves every entry out of libraryDir's .trash back into libraryDir,
// reversing the most recent Trash call. Returns the names restored.
func Restore(libraryDir string) ([]string, error) {
	trash := trashDir(libraryDir)
	names, err := ListSkills(trash)
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		if err := os.Rename(filepath.Join(trash, name), filepath.Join(libraryDir, name)); err != nil {
			return nil, fmt.Errorf("restore skill %q: %w", name, err)
		}
	}
	return names, nil
}

// PurgeTrash removes any content left in libraryDir's .trash from a prior
// Trash call. It is called at the start of every mutating skills command
// (not just Trash itself), since undo only ever reverses the single most
// recent operation: once a different op overwrites the undo record, any
// earlier trashed content is unreachable and should not accumulate forever.
func PurgeTrash(libraryDir string) error {
	if err := os.RemoveAll(trashDir(libraryDir)); err != nil {
		return fmt.Errorf("purge trash: %w", err)
	}
	return nil
}

// ReferencingRules returns the rules (in order) whose Skills list includes
// name, so a caller can warn when a skill is deleted from the library while
// a rule still selects it by name.
func ReferencingRules(rules []Rule, name string) []Rule {
	var out []Rule
	for _, r := range rules {
		if slices.Contains(r.Skills, name) {
			out = append(out, r)
		}
	}
	return out
}
