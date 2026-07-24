package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/fallback"
	"github.com/alexrios/halo/internal/mount"
	"github.com/alexrios/halo/internal/skills"
)

// ClaudeCmd mounts the union and launches claude inside it. Any arguments after
// the flags are passed through to claude verbatim.
type ClaudeCmd struct {
	Lite     bool     `xor:"engine" help:"no-FUSE fallback (files visible during session)."`
	FuseOnly bool     `name:"fuse-only" xor:"engine" help:"require the FUSE mount; abort instead of falling back to --lite."`
	Args     []string `arg:"" optional:"" passthrough:"" help:"arguments passed through to claude."`
}

func (c *ClaudeCmd) Run() error {
	return runAgent(agents.Claude, c.Lite, c.FuseOnly, c.Args)
}

// CodexCmd mounts the union and launches Codex inside it.
type CodexCmd struct {
	Lite     bool     `xor:"engine" help:"no-FUSE fallback (files visible during session)."`
	FuseOnly bool     `name:"fuse-only" xor:"engine" help:"require the FUSE mount; abort instead of falling back to --lite."`
	Args     []string `arg:"" optional:"" passthrough:"" help:"arguments passed through to codex."`
}

func (c *CodexCmd) Run() error {
	return runAgent(agents.Codex, c.Lite, c.FuseOnly, c.Args)
}

// KimiCmd mounts the union and launches Kimi inside it.
type KimiCmd struct {
	Lite     bool     `xor:"engine" help:"no-FUSE fallback (files visible during session)."`
	FuseOnly bool     `name:"fuse-only" xor:"engine" help:"require the FUSE mount; abort instead of falling back to --lite."`
	Args     []string `arg:"" optional:"" passthrough:"" help:"arguments passed through to kimi."`
}

func (c *KimiCmd) Run() error {
	return runAgent(agents.Kimi, c.Lite, c.FuseOnly, c.Args)
}

func runAgent(kind agents.Kind, lite, fuseOnly bool, args []string) error {
	ctx, err := load()
	if err != nil {
		return err
	}
	enabled, err := entryAgents(ctx.entry)
	if err != nil {
		return err
	}
	if !agents.Contains(enabled, kind) {
		return fmt.Errorf("%s is not enabled for this repo; run `halo init --agent %s`", kind, kind)
	}
	spec, err := agents.Get(kind)
	if err != nil {
		return err
	}
	managed, err := agents.Managed(enabled)
	if err != nil {
		return err
	}

	if err := injectSkills(ctx, spec); err != nil {
		fmt.Fprintf(os.Stderr, "halo: skills: %v\n", err)
	}

	if lite {
		return runExit(fallback.Run(ctx.repo, ctx.entry.Store, managed, spec.Executable, args))
	}

	// Try FUSE first. Any failure — no engine present, or a mount that won't
	// come up — degrades to lite, unless --fuse-only pins us to FUSE, in which
	// case we abort with an actionable error rather than silently weakening the
	// invisibility guarantee.
	if err := mount.EngineAvailable(); err != nil {
		if fuseOnly {
			return fmt.Errorf("--fuse-only: FUSE engine unavailable: %w", err)
		}
		fmt.Fprintf(os.Stderr, "halo: FUSE unavailable (%v); falling back to --lite\n", err)
		return runExit(fallback.Run(ctx.repo, ctx.entry.Store, managed, spec.Executable, args))
	}

	server, err := mount.Mount(ctx.repo, ctx.entry.Store, ctx.entry.Mount, managed)
	if err != nil {
		if fuseOnly {
			return fmt.Errorf("--fuse-only: FUSE mount failed: %w", err)
		}
		fmt.Fprintf(os.Stderr, "halo: FUSE mount failed (%v); falling back to --lite\n", err)
		return runExit(fallback.Run(ctx.repo, ctx.entry.Store, managed, spec.Executable, args))
	}
	// Ensure teardown on signal as well as normal exit.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		_ = server.Unmount()
	}()
	defer server.Unmount()

	cmd := exec.Command(spec.Executable, args...)
	cmd.Dir = ctx.entry.Mount
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	runErr := cmd.Run()
	// runExit may os.Exit on a nonzero child exit, which bypasses the
	// deferred server.Unmount() and leaks the FUSE mount. Tear down
	// explicitly first. The defer remains a backstop for earlier returns;
	// a redundant second Unmount returns an already-ignored error.
	_ = server.Unmount()
	return runExit(runErr)
}

// injectSkills computes this agent's project-tier selection and symlinks it
// into the agent-native store directory, where FUSE/lite exposes it.
//
// A repo that has never touched this feature (no rules configured, and
// nothing previously materialized) stays a strict no-op. Once a target has
// been materialized, Reconcile keeps running even with no rules so clearing a
// rules file removes stale halo links.
func injectSkills(ctx *repoContext, spec agents.Spec) error {
	rules, err := skills.LoadRules(agentRulesPath(ctx.home, spec))
	if err != nil {
		return err
	}
	target := filepath.Join(ctx.entry.Store, spec.ProjectSkills)
	if len(rules) == 0 {
		if _, err := os.Lstat(target); os.IsNotExist(err) {
			return nil
		}
	}
	selected, err := skills.Select(ctx.repo, rules)
	if err != nil {
		return err
	}
	return skills.Reconcile(target, libraryDir(ctx.home), selected)
}

// runExit propagates a child process exit code instead of always returning 1.
func runExit(err error) error {
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		os.Exit(ee.ExitCode())
	}
	return err
}
