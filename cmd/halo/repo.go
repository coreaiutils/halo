package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/registry"
)

// repoContext resolves the current repo and its registry entry.
type repoContext struct {
	home  string
	repo  string
	entry registry.Entry
}

// resolveRepoRoot returns the canonical absolute path of the repo containing the
// cwd (git toplevel if available, else cwd).
func resolveRepoRoot() (string, error) {
	if out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output(); err == nil {
		if p := strings.TrimSpace(string(out)); p != "" {
			return canonical(p)
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}
	return canonical(cwd)
}

func canonical(p string) (string, error) {
	abs, err := filepath.Abs(p)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		return resolved, nil
	}
	return abs, nil
}

// load returns the context for the current repo, requiring `halo init` first.
func load() (*repoContext, error) {
	home, err := registry.Home()
	if err != nil {
		return nil, err
	}
	repo, err := resolveRepoRoot()
	if err != nil {
		return nil, err
	}
	reg, err := registry.Load()
	if err != nil {
		return nil, err
	}
	entry, ok := reg.ByRealPath(repo)
	if !ok {
		return nil, fmt.Errorf("repo %s is not managed; run `halo init` here first", repo)
	}
	return &repoContext{home: home, repo: repo, entry: entry}, nil
}

func entryAgents(entry registry.Entry) ([]agents.Kind, error) {
	kinds, err := agents.Enabled(entry.Agents)
	if err != nil {
		return nil, fmt.Errorf("registry entry for %s: %w", entry.RealPath, err)
	}
	return kinds, nil
}

func entryManaged(entry registry.Entry) ([]string, error) {
	kinds, err := entryAgents(entry)
	if err != nil {
		return nil, err
	}
	return agents.Managed(kinds)
}
