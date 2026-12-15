package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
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

// RunCmd mounts the union and launches an arbitrary command inside it, useful
// for any AGENTS.md-compatible CLI agent (e.g. kimi, amp, opencode) without
// requiring a dedicated halo subcommand.
type RunCmd struct {
	Lite     bool     `xor:"engine" help:"no-FUSE fallback (files visible during session)."`
	FuseOnly bool     `name:"fuse-only" xor:"engine" help:"require the FUSE mount; abort instead of falling back to --lite."`
	Command  string   `arg:"" help:"executable to run inside the mounted repo."`
	Args     []string `arg:"" optional:"" passthrough:"" help:"arguments passed through to the command."`
}

func (c *RunCmd) Run() error {
	ctx, err := load()
	if err != nil {
		return err
	}
	managed, mountProjs, liteProjs, err := entrySurface(ctx.entry)
	if err != nil {
		return err
	}
	return runInMount(ctx, managed, mountProjs, liteProjs, c.Lite, c.FuseOnly, c.Command, c.Args)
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
	managed, mountProjs, liteProjs, err := entrySurface(ctx.entry)
	if err != nil {
		return err
	}

	if withSkills, err := skillArgs(ctx, spec, args); err != nil {
		fmt.Fprintf(os.Stderr, "halo: skills: %v\n", err)
	} else {
		args = withSkills
	}

	return runInMount(ctx, managed, mountProjs, liteProjs, lite, fuseOnly, spec.Executable, args)
}

func runInMount(
	ctx *repoContext,
	managed []string,
	mountProjs []mount.Projection,
	liteProjs []fallback.Projection,
	lite, fuseOnly bool,
	executable string,
	args []string,
) error {
	requirement := "--fuse-only"
	if len(ctx.entry.StorePaths()) > 1 {
		requirement = "multiple stores require FUSE"
		if lite {
			return fmt.Errorf("multiple stores require FUSE; --lite is unavailable")
		}
		fuseOnly = true
	}
	if lite {
		return runExit(fallback.Run(ctx.repo, ctx.entry.Store, managed, liteProjs, executable, args))
	}

	// Try FUSE first. Any failure — no engine present, or a mount that won't
	// come up — degrades to lite, unless --fuse-only pins us to FUSE, in which
	// case we abort with an actionable error rather than silently weakening the
	// invisibility guarantee.
	if err := mount.EngineAvailable(); err != nil {
		if fuseOnly {
			return fmt.Errorf("%s: FUSE engine unavailable: %w", requirement, err)
		}
		fmt.Fprintf(os.Stderr, "halo: FUSE unavailable (%v); falling back to --lite\n", err)
		return runExit(fallback.Run(ctx.repo, ctx.entry.Store, managed, liteProjs, executable, args))
	}

	server, err := mount.Mount(ctx.entry, managed, mountProjs)
	if err != nil {
		if fuseOnly {
			return fmt.Errorf("%s: FUSE mount failed: %w", requirement, err)
		}
		fmt.Fprintf(os.Stderr, "halo: FUSE mount failed (%v); falling back to --lite\n", err)
		return runExit(fallback.Run(ctx.repo, ctx.entry.Store, managed, liteProjs, executable, args))
	}
	// Ensure teardown on signal as well as normal exit.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		_ = server.Unmount()
	}()
	defer server.Unmount()

	cmd := exec.Command(executable, args...)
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

// skillArgs prepends the flags that show the skills selected for this repo
// (the agent's global set plus whatever its rules file selects) and hide every
// other skill the agent would load globally. Nothing is written into the repo
// or the store, so a session launched without halo simply sees every skill.
//
// An agent without a rules file is a strict no-op, as is an agent halo doesn't
// manage skills for.
func skillArgs(ctx *repoContext, spec agents.Spec, args []string) ([]string, error) {
	if len(spec.GlobalSkills) == 0 {
		return args, nil
	}
	cfg, err := skills.LoadRules(agentRulesPath(ctx.home, spec))
	if err != nil || cfg == nil {
		return args, err
	}
	shown, hidden, err := partitionSkills(ctx.home, ctx.repo, spec, cfg)
	if err != nil || len(shown)+len(hidden) == 0 {
		return args, err
	}

	switch spec.Kind {
	case agents.Claude:
		for _, a := range args {
			if a == "--settings" || strings.HasPrefix(a, "--settings=") {
				return args, errors.New("--settings was passed explicitly; not hiding any skills")
			}
		}
		data, err := skills.ClaudeSettings(shown, hidden, cfg.HideMode())
		if err != nil {
			return args, err
		}
		path := filepath.Join(ctx.home, "skills-settings", ctx.entry.ID+".json")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return args, err
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return args, err
		}
		return append([]string{"--settings", path}, args...), nil
	case agents.Codex:
		if cfg.HideMode() != skills.HideOff {
			return args, fmt.Errorf("%s: codex only supports hide %q", spec.RulesFile, skills.HideOff)
		}
		return append([]string{"-c", skills.CodexConfig(shown, hidden)}, args...), nil
	}
	return args, nil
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
