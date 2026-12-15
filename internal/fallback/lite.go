// Package fallback implements the no-FUSE "lite" mode: it symlinks the store's
// AI files into the repo for the duration of an agent session and removes them
// on exit. Unlike the FUSE union, the files are visible while the session runs
// (in `ls`, IDE, grep) — a deliberately weaker guarantee, logged on use.
package fallback

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// Projection maps a virtual repo-relative path to a canonical store-relative
// path. Top-level projections (e.g. CLAUDE.md -> AGENTS.md) are materialized
// as symlinks into the store; nested projections (e.g. .claude/skills) require
// FUSE and are skipped with a warning.
type Projection struct {
	Virtual string
	Target  string
}

// Run reconciles any leftover halo symlinks, links the store's managed files
// and root projections into repoDir, runs executable there, then removes the
// links. Leftovers from a crashed prior run are cleaned up on the next run.
func Run(repoDir, storeDir string, managed []string, projections []Projection, executable string, args []string) error {
	cleanNames := cleanupNames(managed, projections)
	// A stale-link cleanup failure on startup is a warning, not a fatal error:
	// link() below refuses to clobber and so will surface any genuine conflict,
	// and aborting here would block the user from running the agent at all.
	if err := reconcile(repoDir, storeDir, cleanNames); err != nil { // clear stale links from a prior crash
		fmt.Fprintf(os.Stderr, "halo: cleanup: %v\n", err)
	}

	fmt.Fprintln(os.Stderr, "halo: --lite mode — AI files are VISIBLE in the repo while this session runs")

	linked, err := link(repoDir, storeDir, managed, projections)
	if err != nil {
		if rerr := reconcile(repoDir, storeDir, cleanNames); rerr != nil {
			fmt.Fprintf(os.Stderr, "halo: cleanup: %v\n", rerr)
		}
		return err
	}
	defer func() {
		// A defer cannot cleanly override the child exit-code-bearing return,
		// so surface any leftover-link cleanup failure on stderr instead.
		var errs error
		for _, name := range linked {
			errs = errors.Join(errs, removeIfOurLink(filepath.Join(repoDir, name), storeDir))
		}
		if errs != nil {
			fmt.Fprintf(os.Stderr, "halo: cleanup: %v\n", errs)
		}
	}()

	cmd := exec.Command(executable, args...)
	cmd.Dir = repoDir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

func cleanupNames(managed []string, projections []Projection) []string {
	names := slices.Clone(managed)
	for _, p := range projections {
		if !strings.Contains(p.Virtual, "/") && !slices.Contains(names, p.Virtual) {
			names = append(names, p.Virtual)
		}
	}
	return names
}

// link symlinks each managed store entry and active root projection into the
// repo, refusing to clobber any existing entry in the repo.
func link(repoDir, storeDir string, managed []string, projections []Projection) ([]string, error) {
	var linked []string
	for _, name := range managed {
		src := filepath.Join(storeDir, name)
		if _, err := os.Lstat(src); err != nil {
			continue // store does not have this entry
		}
		dst := filepath.Join(repoDir, name)
		if _, err := os.Lstat(dst); err == nil {
			return linked, fmt.Errorf("%q already exists in repo; refusing to overwrite", name)
		}
		if err := os.Symlink(src, dst); err != nil {
			return linked, err
		}
		linked = append(linked, name)
	}
	for _, p := range projections {
		if strings.Contains(p.Virtual, "/") {
			if _, err := os.Lstat(filepath.Join(storeDir, filepath.FromSlash(p.Virtual))); err != nil {
				if _, err := os.Lstat(filepath.Join(storeDir, filepath.FromSlash(p.Target))); err == nil {
					fmt.Fprintf(os.Stderr, "halo: --lite mode skips nested projection %s -> %s (use FUSE for full projection)\n", p.Virtual, p.Target)
				}
			}
			continue
		}
		if slices.Contains(linked, p.Virtual) {
			continue // physical store entry already linked
		}
		src := filepath.Join(storeDir, filepath.FromSlash(p.Target))
		if _, err := os.Lstat(src); err != nil {
			continue // canonical target does not exist in store
		}
		dst := filepath.Join(repoDir, p.Virtual)
		if _, err := os.Lstat(dst); err == nil {
			return linked, fmt.Errorf("%q already exists in repo; refusing to overwrite", p.Virtual)
		}
		if err := os.Symlink(src, dst); err != nil {
			return linked, err
		}
		linked = append(linked, p.Virtual)
	}
	return linked, nil
}

// reconcile removes any managed-name entries in the repo that are halo symlinks
// (i.e. point into the store), tolerating leftovers from a crashed run.
func reconcile(repoDir, storeDir string, names []string) error {
	var errs error
	for _, name := range names {
		errs = errors.Join(errs, removeIfOurLink(filepath.Join(repoDir, name), storeDir))
	}
	return errs
}

// removeIfOurLink deletes path only if it is a symlink whose target resolves
// into storeDir — guaranteeing we never delete a real file. It returns nil when
// path is not one of our links (a no-op is not an error) and a wrapped error
// only when it identified one of our links but os.Remove failed.
func removeIfOurLink(path, storeDir string) error {
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return nil // never touch a non-symlink (a real file)
	}
	target, err := os.Readlink(path)
	if err != nil {
		return nil
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}

	// Resolve the store root's symlink components once so the containment check
	// below compares canonical paths. If the store root itself can't be resolved
	// we have no trustworthy boundary, so leave the link alone.
	storeRoot, err := filepath.EvalSymlinks(storeDir)
	if err != nil {
		return nil
	}

	parent, err := filepath.EvalSymlinks(filepath.Dir(target))
	if err != nil {
		return nil // no trustworthy boundary; leave unknown links alone
	}
	if !contains(storeRoot, filepath.Join(parent, filepath.Base(target))) {
		return nil
	}

	if err := os.Remove(path); err != nil {
		return fmt.Errorf("remove %s: %w", path, err)
	}
	return nil
}

// contains reports whether p is root itself or lies beneath it, using the
// canonical (already symlink-resolved) paths supplied by the caller.
func contains(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && filepath.IsLocal(rel)
}
