package main

import (
	"fmt"
	"strings"

	"github.com/alexrios/halo/internal/registry"
	"github.com/alexrios/halo/internal/store"
)

// InitCmd registers the current repo and moves any existing CLAUDE.md/.claude
// into the store so the repo tree stays clean.
type InitCmd struct{}

func (InitCmd) Run() error {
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

	moved, err := store.MoveIn(repo, storeDir)
	if err != nil {
		return err
	}
	created, err := store.Scaffold(storeDir)
	if err != nil {
		return err
	}
	if err := store.SeedExclude(repo); err != nil {
		return err
	}

	// Register under the interprocess lock so a concurrent `halo init` can't
	// drop this entry via a stale read-modify-write.
	if err := registry.Update(func(reg *registry.Registry) error {
		reg.Put(registry.Entry{ID: id, RealPath: repo, Store: storeDir, Mount: mountDir})
		return nil
	}); err != nil {
		return err
	}

	fmt.Printf("Registered %s\n  store: %s\n", repo, storeDir)
	if len(moved) > 0 {
		fmt.Printf("  moved into store (now invisible in repo): %s\n", strings.Join(moved, ", "))
	}
	if created {
		fmt.Println("  created starter CLAUDE.md (edit with `halo edit`)")
	}
	fmt.Println("Next: `halo claude` to work with the context mounted.")
	return nil
}
