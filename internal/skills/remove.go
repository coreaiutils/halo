package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
)

// Remove deletes each named skill directory from libraryDir. Every name is
// validated to exist as a library skill before anything is deleted, so a
// typo or missing name aborts the whole call rather than deleting a partial
// set.
func Remove(libraryDir string, names []string) error {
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
	for _, name := range names {
		if err := os.RemoveAll(filepath.Join(libraryDir, name)); err != nil {
			return fmt.Errorf("remove skill %q: %w", name, err)
		}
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
