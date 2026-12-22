package main

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"time"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/native"
	"github.com/alexrios/halo/internal/overlay"
	"github.com/alexrios/halo/internal/registry"
	"github.com/alexrios/halo/internal/skills"
)

// DoctorCmd checks native capabilities, agent executables and per-repo health.
// It prints every check and fails if any of them found a problem.
type DoctorCmd struct{}

func (DoctorCmd) Run() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	healthy := true
	if err := native.CheckCodex(ctx, ""); err != nil {
		healthy = false
		fmt.Printf("native API:  unavailable (%v)\n", err)
	} else {
		fmt.Println("native API:  ok (external skills and instructions)")
	}
	for _, kind := range agents.All() {
		spec, _ := agents.Get(kind)
		if _, err := exec.LookPath(spec.Executable); err != nil {
			healthy = false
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
			healthy = false
			fmt.Printf("  agents:  INVALID (%v)\n", err)
		} else {
			fmt.Printf("  agents:  %v\n", agents.Strings(enabled))
		}
		if _, err := overlay.Build(e); err != nil {
			healthy = false
			fmt.Printf("  stores: INVALID (%v)\n", err)
		} else {
			fmt.Println("  store:   ok")
		}
		if err := native.CheckRoot(e.RealPath); err != nil {
			healthy = false
			fmt.Printf("  native:  blocked (%v)\n", err)
		}
	}

	home, err := registry.Home()
	if err != nil {
		return err
	}
	skillsOK, err := checkSkills(home)
	if err != nil {
		return err
	}
	if !healthy || !skillsOK {
		return errors.New("doctor found problems")
	}
	return nil
}

// checkSkills reports global-set and rules-file entries that name a skill
// the agent doesn't have installed: those silently select nothing at launch
// otherwise, surfacing only as "why didn't this skill load".
func checkSkills(home string) (ok bool, err error) {
	var issues []string
	for _, spec := range skillAgents() {
		all, err := discoverSkills(spec)
		if err != nil {
			return false, err
		}
		names := skills.Names(all)

		global, err := skills.LoadGlobal(agentGlobalPath(home, spec))
		if err != nil {
			return false, err
		}
		for _, name := range global {
			if !slices.Contains(names, name) {
				issues = append(issues, fmt.Sprintf("%s global set references missing skill %q", spec.Kind, name))
			}
		}

		cfg, err := skills.LoadRules(agentRulesPath(home, spec))
		if err != nil {
			issues = append(issues, err.Error())
			continue
		}
		if cfg == nil {
			continue
		}
		for _, r := range cfg.Rules {
			for _, name := range r.Skills {
				if !slices.Contains(names, name) {
					issues = append(issues, fmt.Sprintf("%s rule %q references missing skill %q", spec.Kind, r.Match, name))
				}
			}
		}
	}

	if len(issues) == 0 {
		fmt.Println("skills:      ok")
		return true, nil
	}
	fmt.Printf("skills:      %d issue(s)\n", len(issues))
	for _, issue := range issues {
		fmt.Printf("  %s\n", issue)
	}
	return false, nil
}
