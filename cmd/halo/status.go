package main

import (
	"fmt"

	"github.com/alexrios/halo/internal/mount"
	"github.com/alexrios/halo/internal/registry"
)

// StatusCmd lists managed repos and their mount state.
type StatusCmd struct{}

func (StatusCmd) Run() error {
	reg, err := registry.Load()
	if err != nil {
		return err
	}
	entries := reg.List()
	if len(entries) == 0 {
		fmt.Println("no repos managed yet — run `halo init` in a repo")
		return nil
	}
	for _, e := range entries {
		state := "idle"
		if mount.Mounted(e.Mount) {
			state = "mounted"
		}
		fmt.Printf("%-8s %s\n         store: %s\n", state, e.RealPath, e.Store)
	}
	return nil
}
