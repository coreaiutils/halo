package main

import (
	"fmt"
	"os"
	"os/exec"
	"slices"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/mount"
	"github.com/alexrios/halo/internal/registry"
	"github.com/alexrios/halo/internal/skills"
)

// DoctorCmd checks FUSE, supported agent executables, and per-repo health.
type DoctorCmd struct{}

func (DoctorCmd) Run() error {
	if err := mount.EngineAvailable(); err != nil {
		fmt.Printf("FUSE engine: NOT available (%v) — --lite still works\n", err)
	} else {
		fmt.Println("FUSE engine: ok")
	}
	for _, kind := range agents.All() {
		spec, _ := agents.Get(kind)
		if _, err := exec.LookPath(spec.Executable); err != nil {
			fmt.Printf("%-12s NOT in PATH\n", kind+":")
		} else {
			fmt.Printf("%-12s ok\n", kind+":")
		}
	}
	reg, err := registry.Load()
	if err != nil {
		return err
	}
	for _, e := range reg.List() {
		fmt.Printf("repo %s\n", e.RealPath)
		enabled, err := entryAgents(e)
		if err != nil {
			fmt.Printf("  agents:  INVALID (%v)\n", err)
		} else {
			fmt.Printf("  agents:  %v\n", agents.Strings(enabled))
		}
		if fi, err := os.Stat(e.Store); err != nil || !fi.IsDir() {
			fmt.Println("  store:   MISSING")
		} else {
			fmt.Println("  store:   ok")
		}
		fmt.Printf("  mounted: %v\n", mount.Mounted(e.Mount))
	}

	home, err := registry.Home()
	if err != nil {
		return err
	}
	return checkSkills(home)
}

// checkSkills reports on the skills library's integrity: a global-set or
// rules-file entry that names a skill missing from the library is a silent
// no-op at Reconcile/Select time otherwise, so doctor surfaces it instead of
// leaving it to be discovered as "why didn't this skill load".
func checkSkills(home string) error {
	lib := libraryDir(home)
	names, err := skills.ListSkills(lib)
	if err != nil {
		return err
	}

	var issues []string
	for _, kind := range agents.All() {
		spec, _ := agents.Get(kind)
		global, err := skills.LoadGlobal(agentGlobalPath(home, spec))
		if err != nil {
			return err
		}
		for _, name := range global {
			if !slices.Contains(names, name) {
				issues = append(issues, fmt.Sprintf("%s global set references missing skill %q", kind, name))
			}
		}

		rules, err := skills.LoadRules(agentRulesPath(home, spec))
		if err != nil {
			return err
		}
		for _, r := range rules {
			for _, name := range r.Skills {
				if !slices.Contains(names, name) {
					issues = append(issues, fmt.Sprintf("%s rule %q references missing skill %q", kind, r.Match, name))
				}
			}
		}
	}

	if len(issues) == 0 {
		fmt.Printf("skills:      ok (%d in library)\n", len(names))
		return nil
	}
	fmt.Printf("skills:      %d issue(s) (%d in library)\n", len(issues), len(names))
	for _, issue := range issues {
		fmt.Printf("  %s\n", issue)
	}
	return nil
}
