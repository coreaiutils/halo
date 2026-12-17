package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/native"
	"github.com/alexrios/halo/internal/skills"
)

// CodexCmd runs Codex in the original checkout.
type CodexCmd struct {
	Resume string   `help:"Resume this repository's native session by UUID."`
	Native bool     `hidden:""` // Accept existing --native launch and resume commands.
	Args   []string `arg:"" optional:"" passthrough:"partial" help:"Pass Codex flags after --."`
}

func (c *CodexCmd) Run() error {
	ctx, err := load()
	if err != nil {
		return err
	}
	if _, err := entryAgents(ctx.entry); err != nil {
		return err
	}
	spec, _ := agents.Get(agents.Codex)
	flags, err := skillFlags(ctx, spec)
	if err != nil {
		return fmt.Errorf("native skills: %w", err)
	}
	args := c.Args
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	return runExit(native.Launch(ctx.home, ctx.entry, c.Resume, flags, args))
}

// skillFlags restricts global skills for both the App Server and the foreground CLI.
func skillFlags(ctx *repoContext, spec agents.Spec) ([]string, error) {
	if len(spec.GlobalSkills) == 0 {
		return nil, nil
	}
	cfg, err := skills.LoadRules(agentRulesPath(ctx.home, spec))
	if err != nil || cfg == nil {
		return nil, err
	}
	shown, hidden, err := partitionSkills(ctx.home, ctx.repo, spec, cfg)
	if err != nil || len(shown)+len(hidden) == 0 {
		return nil, err
	}

	return []string{"-c", skills.CodexConfig(shown, hidden)}, nil
}

// partitionSkills splits the skills spec's agent loads globally into those in
// its global set or selected by cfg for repo, and the rest.
func partitionSkills(home, repo string, spec agents.Spec, cfg *skills.Config) (shown, hidden []skills.Skill, err error) {
	all, err := discoverSkills(spec)
	if err != nil {
		return nil, nil, err
	}
	global, err := skills.LoadGlobal(agentGlobalPath(home, spec))
	if err != nil {
		return nil, nil, err
	}
	selected, err := skills.Select(repo, cfg.Rules)
	if err != nil {
		return nil, nil, err
	}
	shown, hidden = skills.Partition(all, append(global, selected...))
	return shown, hidden, nil
}

// runExit propagates a child process exit code instead of always returning 1.
func runExit(err error) error {
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		os.Exit(ee.ExitCode())
	}
	return err
}
