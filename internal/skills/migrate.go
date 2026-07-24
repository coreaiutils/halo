package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Preflight validates that every skill directory in src can move into dst
// without a name collision, returning the names that would move (sorted).
// It touches nothing on disk beyond reading directory listings, so a caller
// (e.g. a --dry-run flag) can surface exactly what Migrate would do,
// including a collision it would refuse.
func Preflight(src, dst string) ([]string, error) {
	names, err := ListSkills(src)
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return nil, nil
	}
	for _, name := range names {
		if _, err := os.Lstat(filepath.Join(dst, name)); err == nil {
			return nil, fmt.Errorf("%q already exists in the library; resolve manually before migrating", name)
		}
	}
	return names, nil
}

// Migrate moves every subdirectory of src into dst (creating dst if
// needed), refusing to clobber a name that already exists in dst. It runs
// Preflight first, then moves the validated names via MoveNames. Returns the
// names it moved, sorted. A missing src is not an error: it just has
// nothing to migrate.
func Migrate(src, dst string) ([]string, error) {
	names, err := Preflight(src, dst)
	if err != nil {
		return nil, err
	}
	return MoveNames(src, dst, names)
}

// MoveNames moves exactly the given names from src into dst (creating dst
// if needed), rolling back any already-moved names if a later rename fails
// — the same two-pass discipline as internal/store.MoveIn — so a partial
// move never happens. A caller that already ran Preflight to preview names
// (e.g. before a confirmation prompt) should pass its result here directly
// rather than calling Migrate, so the set actually moved is exactly the set
// that was previewed and confirmed, with no second Preflight in between
// that could see a changed src and move a different set than was shown.
func MoveNames(src, dst string, names []string) ([]string, error) {
	if len(names) == 0 {
		return nil, nil
	}

	if err := os.MkdirAll(dst, 0o755); err != nil {
		return nil, err
	}
	var moved []string
	for _, name := range names {
		if err := os.Rename(filepath.Join(src, name), filepath.Join(dst, name)); err != nil {
			for _, done := range moved {
				_ = os.Rename(filepath.Join(dst, done), filepath.Join(src, done))
			}
			return nil, fmt.Errorf("move %s into library: %w", name, err)
		}
		moved = append(moved, name)
	}
	return moved, nil
}

// ListSkills lists the skill directory names under dir, sorted. A missing
// dir is not an error — it just has no skills yet. Dot-prefixed entries
// (e.g. the library's ".trash" used by Trash/Restore) are never skills and
// are excluded.
func ListSkills(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	return names, nil
}
