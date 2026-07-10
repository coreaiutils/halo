package skills

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Reconcile makes targetDir's entries match selected: it symlinks in any
// selected name found in libraryDir that isn't already correctly linked, and
// removes any existing entry that is a halo-owned symlink (one that resolves
// into libraryDir) no longer in selected. It is the shared primitive behind
// both the global skill set (targetDir = ~/.claude/skills) and a repo's
// project-tier set (targetDir = <store>/.claude/skills).
//
// It never deletes or overwrites an entry that isn't a symlink into
// libraryDir — a real directory or a foreign symlink is left alone, and a
// collision on a to-be-selected name is reported (joined into the returned
// error) rather than clobbered, so one bad name never blocks the rest of the
// selection from being applied. A name containing a path separator or ".."
// is rejected outright rather than joined into a path. A halo-owned link
// that points at the wrong library entry (e.g. a stale link left over from a
// previous selection) is safe to replace, since we own it — it is relinked,
// not treated as a foreign collision.
func Reconcile(targetDir, libraryDir string, selected []string) error {
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		return err
	}

	var errs error
	want := make(map[string]bool, len(selected))
	var valid []string
	for _, name := range selected {
		if !ValidSkillName(name) {
			errs = errors.Join(errs, fmt.Errorf("invalid skill name %q: skipping", name))
			continue
		}
		want[name] = true
		valid = append(valid, name)
	}

	entries, err := os.ReadDir(targetDir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if want[e.Name()] {
			continue
		}
		if err := removeIfOurs(filepath.Join(targetDir, e.Name()), libraryDir); err != nil {
			errs = errors.Join(errs, err)
		}
	}

	for _, name := range valid {
		dst := filepath.Join(targetDir, name)
		src := filepath.Join(libraryDir, name)

		if fi, err := os.Lstat(dst); err == nil {
			isOurLink := fi.Mode()&os.ModeSymlink != 0 && isOurs(dst, libraryDir)
			if isOurLink && linksTo(dst, src) {
				continue // already correctly linked
			}
			if !isOurLink {
				errs = errors.Join(errs, fmt.Errorf("skill %q: %s already exists and is not a halo-managed link; leaving it alone", name, dst))
				continue
			}
			// Ours, but pointing at a different library entry: safe to
			// replace since we own the link.
			if err := os.Remove(dst); err != nil {
				errs = errors.Join(errs, fmt.Errorf("relink skill %q: %w", name, err))
				continue
			}
		}

		srcInfo, err := os.Lstat(src)
		if err != nil {
			errs = errors.Join(errs, fmt.Errorf("skill %q not found in library: %w", name, err))
			continue
		}
		if !srcInfo.IsDir() {
			errs = errors.Join(errs, fmt.Errorf("skill %q in the library is not a directory", name))
			continue
		}
		if err := os.Symlink(src, dst); err != nil {
			errs = errors.Join(errs, fmt.Errorf("link skill %q: %w", name, err))
		}
	}
	return errs
}

// ValidSkillName reports whether name is safe to join into a path as a
// single skill directory element: non-empty, containing no path separator,
// and not "." or "..".
func ValidSkillName(name string) bool {
	return name != "" && name != "." && name != ".." && filepath.Base(name) == name
}

// linksTo reports whether the symlink at path points exactly at target (the
// literal string Reconcile itself would have written via os.Symlink).
func linksTo(path, target string) bool {
	got, err := os.Readlink(path)
	return err == nil && got == target
}

// isOurs reports whether the entry at path is a symlink whose target
// resolves inside root. This mirrors internal/fallback's removeIfOurLink
// ownership check (duplicated rather than shared: it's a small, independent
// safety primitive and the two packages have no other reason to depend on
// each other), so Reconcile never deletes or overwrites a file it did not
// create itself.
func isOurs(path, root string) bool {
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return false
	}
	target, err := os.Readlink(path)
	if err != nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(resolvedRoot, filepath.Join(parent, filepath.Base(target)))
	return err == nil && filepath.IsLocal(rel)
}

// removeIfOurs deletes path only if isOurs reports true for it. A path that
// isn't one of our links is left alone silently (not an error); an
// identified link that fails to remove is a wrapped error.
func removeIfOurs(path, libraryDir string) error {
	if !isOurs(path, libraryDir) {
		return nil
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}
