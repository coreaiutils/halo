// Package store manages a repo's AI-context store: the directory under ~/.halo
// that physically holds CLAUDE.md and .claude/ so they never live in the repo.
package store

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Managed is the set of top-level entries halo overlays into a repo. These are
// the only paths that resolve to the store; everything else is the real repo.
var Managed = []string{"CLAUDE.md", ".claude"}

const scaffold = `<!-- Managed by halo. This file lives in ~/.halo/store, never in the repo. -->
# Project context

Write repo-specific guidance for Claude here.
`

// Scaffold ensures the store directory exists and creates a starter CLAUDE.md if
// the store has no managed files yet. Returns true if it created the starter.
func Scaffold(storeDir string) (created bool, err error) {
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		return false, err
	}
	for _, name := range Managed {
		if _, err := os.Lstat(filepath.Join(storeDir, name)); err == nil {
			return false, nil // store already populated; leave it alone
		}
	}
	if err := os.WriteFile(filepath.Join(storeDir, "CLAUDE.md"), []byte(scaffold), 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// MoveIn relocates any managed files that already exist in the repo into the
// store, leaving the repo tree clean. It refuses to clobber an existing store
// entry. Returns the list of paths it moved.
func MoveIn(repoDir, storeDir string) ([]string, error) {
	var moved []string
	for _, name := range Managed {
		src := filepath.Join(repoDir, name)
		fi, err := os.Lstat(src) // Lstat: do not follow links, we inspect the link itself
		if err != nil {
			continue // not present in repo
		}
		// Refuse symlinks: moving one into the store would make its external
		// target halo's source, silently exposing content from outside the repo.
		if fi.Mode()&os.ModeSymlink != 0 {
			return moved, fmt.Errorf("%q is a symlink; refusing to move it into the store", name)
		}
		dst := filepath.Join(storeDir, name)
		if _, err := os.Lstat(dst); err == nil {
			return moved, fmt.Errorf("%q exists in both repo and store; resolve manually", name)
		}
		if err := os.MkdirAll(storeDir, 0o755); err != nil {
			return moved, err
		}
		if err := os.Rename(src, dst); err != nil {
			return moved, fmt.Errorf("move %s into store: %w", name, err)
		}
		moved = append(moved, name)
	}
	return moved, nil
}

// SeedExclude appends the managed names to <repo>/.git/info/exclude (idempotent)
// so the union view stays git-clean if the agent runs git inside the mount. A
// no-op when the repo is not a git working tree.
func SeedExclude(repoDir string) error {
	infoDir := filepath.Join(repoDir, ".git", "info")
	if fi, err := os.Stat(filepath.Join(repoDir, ".git")); err != nil || !fi.IsDir() {
		return nil // not a standard git repo; nothing to seed
	}
	if err := os.MkdirAll(infoDir, 0o755); err != nil {
		return err
	}
	excludePath := filepath.Join(infoDir, "exclude")
	existing := map[string]bool{}
	if data, err := os.ReadFile(excludePath); err == nil {
		for line := range strings.SplitSeq(string(data), "\n") {
			existing[strings.TrimSpace(line)] = true
		}
	}
	var add []string
	for _, name := range Managed {
		if !existing[name] {
			add = append(add, name)
		}
	}
	if len(add) == 0 {
		return nil
	}
	f, err := os.OpenFile(excludePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	block := "\n# added by halo\n" + strings.Join(add, "\n") + "\n"
	_, err = f.WriteString(block)
	return err
}
