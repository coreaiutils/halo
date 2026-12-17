// Package store manages a repo's AI-context store under ~/.halo.
package store

import (
	"fmt"
	"os"
	"path/filepath"
)

// Scaffold ensures the store exists and creates scaffoldName when none of this
// agent's managed entries exists. It never overwrites an existing entry.
func Scaffold(storeDir string, managed []string, scaffoldName, contents string) (created bool, err error) {
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		return false, err
	}
	for _, name := range managed {
		if _, err := os.Lstat(filepath.Join(storeDir, name)); err == nil {
			return false, nil // store already populated; leave it alone
		}
	}
	if err := os.WriteFile(filepath.Join(storeDir, scaffoldName), []byte(contents), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// MoveIn relocates any managed files that already exist in the repo into the
// store, leaving the repo tree clean. It refuses to clobber an existing store
// entry. Returns the list of paths it moved.
func MoveIn(repoDir, storeDir string, managed []string) ([]string, error) {
	// PASS 1 (preflight): validate every managed entry before touching anything,
	// so a refusal on a later name can't leave an earlier name half-moved.
	var toMove []string
	for _, name := range managed {
		src := filepath.Join(repoDir, name)
		fi, err := os.Lstat(src) // Lstat: do not follow links, we inspect the link itself
		if err != nil {
			continue // not present in repo
		}
		// Refuse symlinks: moving one into the store would make its external
		// target halo's source, silently exposing content from outside the repo.
		if fi.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%q is a symlink; refusing to move it into the store", name)
		}
		if _, err := os.Lstat(filepath.Join(storeDir, name)); err == nil {
			return nil, fmt.Errorf("%q exists in both repo and store; resolve manually", name)
		}
		toMove = append(toMove, name)
	}

	// PASS 2 (mutate): all entries passed preflight, so move them. If a rename
	// fails partway (e.g. an I/O error), best-effort roll back the already-moved
	// names so a failure never leaves a partial move behind.
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		return nil, err
	}
	var moved []string
	for _, name := range toMove {
		src := filepath.Join(repoDir, name)
		dst := filepath.Join(storeDir, name)
		if err := os.Rename(src, dst); err != nil {
			for _, done := range moved {
				// Best-effort rollback; ignore errors, the original failure wins.
				_ = os.Rename(filepath.Join(storeDir, done), filepath.Join(repoDir, done))
			}
			return nil, fmt.Errorf("move %s into store: %w", name, err)
		}
		moved = append(moved, name)
	}
	return moved, nil
}
