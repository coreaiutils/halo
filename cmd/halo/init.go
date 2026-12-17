package main

import (
	"fmt"
	"strings"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/registry"
	"github.com/alexrios/halo/internal/store"
)

// InitCmd registers the repo and moves its canonical context to the store.
type InitCmd struct {
	Agent string `name:"agent" enum:"codex,all" default:"codex" help:"Manage canonical context for Codex (all is an alias)."`
}

func (c *InitCmd) Run() error {
	home, err := registry.Home()
	if err != nil {
		return err
	}
	repo, err := resolveRepoRoot()
	if err != nil {
		return err
	}
	id := registry.ID(repo)
	storeDir := registry.StorePath(home, id)

	selection := c.Agent
	if selection == "" {
		selection = "all"
	}
	selected, err := agents.Selection(selection)
	if err != nil {
		return err
	}
	reg, err := registry.Load()
	if err != nil {
		return err
	}
	existing, registered := reg.ByRealPath(repo)
	var enabled []agents.Kind
	if registered {
		enabled, err = agents.Enabled(existing.Agents)
		if err != nil {
			return fmt.Errorf("registry entry for %s: %w", repo, err)
		}
		id, storeDir = existing.ID, existing.Store
	}
	merged := agents.Merge(enabled, selected)

	selectedManaged, err := agents.Managed(selected)
	if err != nil {
		return err
	}
	moved, err := store.MoveIn(repo, storeDir, selectedManaged)
	if err != nil {
		return err
	}

	created, err := store.Scaffold(
		storeDir,
		[]string{agents.CanonicalGuidance},
		agents.CanonicalGuidance,
		agents.CanonicalScaffold,
	)
	if err != nil {
		return err
	}

	// Register under the interprocess lock so a concurrent `halo init` can't
	// drop this entry via a stale read-modify-write.
	if err := registry.Update(func(reg *registry.Registry) error {
		if current, ok := reg.ByRealPath(repo); ok {
			currentAgents, err := agents.Enabled(current.Agents)
			if err != nil {
				return err
			}
			merged = agents.Merge(currentAgents, selected)
		}
		reg.Put(registry.Entry{
			ID:             id,
			RealPath:       repo,
			Store:          storeDir,
			Stores:         reg.Entries[id].Stores,
			ConflictPolicy: reg.Entries[id].ConflictPolicy,
			Agents:         agents.Strings(merged),
		})
		return nil
	}); err != nil {
		return err
	}

	fmt.Printf("Registered %s\n  store: %s\n", repo, storeDir)
	if len(moved) > 0 {
		fmt.Printf("  moved into store (now invisible in repo): %s\n", strings.Join(moved, ", "))
	}
	if created {
		fmt.Printf("  created starter %s (edit with `halo edit`)\n", agents.CanonicalGuidance)
	}
	fmt.Printf("  agents: %s\n", strings.Join(agents.Strings(merged), ", "))
	var cmds []string
	for _, kind := range merged {
		cmds = append(cmds, fmt.Sprintf("`halo %s`", kind))
	}
	fmt.Printf("Next: %s to start with the registered context.\n", strings.Join(cmds, ", "))
	return nil
}
