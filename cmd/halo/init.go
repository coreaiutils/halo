package main

import (
	"fmt"
	"strings"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/mount"
	"github.com/alexrios/halo/internal/registry"
	"github.com/alexrios/halo/internal/store"
)

// InitCmd registers the current repo and moves the selected agent's context
// surface into the store so the repo tree stays clean.
type InitCmd struct {
	Agent string `name:"agent" enum:"claude,codex,kimi,all" default:"claude" help:"Agent context to manage: claude, codex, kimi, or all."`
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
	mountDir := registry.MountPath(home, id)

	selection := c.Agent
	if selection == "" {
		selection = string(agents.Claude)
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
		storeDir, mountDir = existing.Store, existing.Mount
	}
	merged := agents.Merge(enabled, selected)
	if len(merged) != len(enabled) && mount.Mounted(mountDir) {
		return fmt.Errorf("repo is mounted; run `halo umount` before enabling another agent")
	}

	selectedManaged, err := agents.Managed(selected)
	if err != nil {
		return err
	}
	moved, err := store.MoveIn(repo, storeDir, selectedManaged)
	if err != nil {
		return err
	}
	var created []string
	for _, kind := range selected {
		spec, err := agents.Get(kind)
		if err != nil {
			return err
		}
		ok, err := store.Scaffold(storeDir, spec.Managed, spec.ScaffoldName, spec.Scaffold)
		if err != nil {
			return err
		}
		if ok {
			created = append(created, spec.ScaffoldName)
		}
	}
	allManaged, err := agents.Managed(merged)
	if err != nil {
		return err
	}
	if err := store.SeedExclude(repo, allManaged); err != nil {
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
			ID:       id,
			RealPath: repo,
			Store:    storeDir,
			Mount:    mountDir,
			Agents:   agents.Strings(merged),
		})
		return nil
	}); err != nil {
		return err
	}

	fmt.Printf("Registered %s\n  store: %s\n", repo, storeDir)
	if len(moved) > 0 {
		fmt.Printf("  moved into store (now invisible in repo): %s\n", strings.Join(moved, ", "))
	}
	for _, name := range created {
		fmt.Printf("  created starter %s (edit with `halo edit`)\n", name)
	}
	fmt.Printf("  agents: %s\n", strings.Join(agents.Strings(merged), ", "))
	var cmds []string
	for _, kind := range merged {
		cmds = append(cmds, fmt.Sprintf("`halo %s`", kind))
	}
	fmt.Printf("Next: %s to work with the context mounted.\n", strings.Join(cmds, ", "))
	return nil
}
