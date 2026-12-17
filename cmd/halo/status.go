package main

import (
	"fmt"
	"strings"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/registry"
)

// StatusCmd lists registered repositories and their context stores.
type StatusCmd struct{}

func (StatusCmd) Run() error {
	reg, err := registry.Load()
	if err != nil {
		return err
	}
	entries := reg.List()
	if len(entries) == 0 {
		fmt.Println("no repos managed yet. Run `halo init` in a repo")
		return nil
	}
	for _, e := range entries {
		enabled, err := entryAgents(e)
		if err != nil {
			return err
		}
		fmt.Printf("%s\n  agents: %s\n  store: %s\n", e.RealPath, strings.Join(agents.Strings(enabled), ", "), strings.Join(e.StorePaths(), "\n  store: "))
	}
	return nil
}
