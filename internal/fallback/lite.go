// Package fallback implements the no-FUSE "lite" mode: it symlinks the store's
// AI files into the repo for the duration of a claude session and removes them
// on exit. Unlike the FUSE union, the files are visible while the session runs
// (in `ls`, IDE, grep) — a deliberately weaker guarantee, logged on use.
package fallback

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/alexrios/halo/internal/store"
)

// Run reconciles any leftover halo symlinks, links the store's managed files
// into repoDir, runs `claude` there, then removes the links. Leftovers from a
// crashed prior run are cleaned up on the next invocation.
func Run(repoDir, storeDir string, claudeArgs []string) error {
	reconcile(repoDir, storeDir) // clear stale links from a prior crash

	fmt.Fprintln(os.Stderr, "halo: --lite mode — AI files are VISIBLE in the repo while this session runs")

	linked, err := link(repoDir, storeDir)
	if err != nil {
		reconcile(repoDir, storeDir)
		return err
	}
	defer func() {
		for _, name := range linked {
			removeIfOurLink(filepath.Join(repoDir, name), storeDir)
		}
	}()

	cmd := exec.Command("claude", claudeArgs...)
	cmd.Dir = repoDir
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}

// link symlinks each managed store entry into the repo, skipping any name that
// already exists as a real file (never clobber the user's content).
func link(repoDir, storeDir string) ([]string, error) {
	var linked []string
	for _, name := range store.Managed {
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
	return linked, nil
}

// reconcile removes any managed-name entries in the repo that are halo symlinks
// (i.e. point into the store), tolerating leftovers from a crashed run.
func reconcile(repoDir, storeDir string) {
	for _, name := range store.Managed {
		removeIfOurLink(filepath.Join(repoDir, name), storeDir)
	}
}

// removeIfOurLink deletes path only if it is a symlink whose target resolves
// into storeDir — guaranteeing we never delete a real file.
func removeIfOurLink(path, storeDir string) {
	fi, err := os.Lstat(path)
	if err != nil || fi.Mode()&os.ModeSymlink == 0 {
		return
	}
	target, err := os.Readlink(path)
	if err != nil {
		return
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(path), target)
	}
	if rel, err := filepath.Rel(storeDir, target); err == nil && filepath.IsLocal(rel) {
		os.Remove(path)
	}
}
