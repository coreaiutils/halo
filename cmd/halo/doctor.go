package main

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/alexrios/halo/internal/mount"
	"github.com/alexrios/halo/internal/registry"
)

// DoctorCmd checks the FUSE engine, claude, and per-repo health.
type DoctorCmd struct{}

func (DoctorCmd) Run() error {
	if err := mount.EngineAvailable(); err != nil {
		fmt.Printf("FUSE engine: NOT available (%v) — --lite still works\n", err)
	} else {
		fmt.Println("FUSE engine: ok")
	}
	if _, err := exec.LookPath("claude"); err != nil {
		fmt.Println("claude:      NOT in PATH")
	} else {
		fmt.Println("claude:      ok")
	}
	reg, err := registry.Load()
	if err != nil {
		return err
	}
	for _, e := range reg.List() {
		fmt.Printf("repo %s\n", e.RealPath)
		if fi, err := os.Stat(e.Store); err != nil || !fi.IsDir() {
			fmt.Println("  store:   MISSING")
		} else {
			fmt.Println("  store:   ok")
		}
		fmt.Printf("  mounted: %v\n", mount.Mounted(e.Mount))
	}
	return nil
}
