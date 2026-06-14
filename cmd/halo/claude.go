package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/alexrios/halo/internal/fallback"
	"github.com/alexrios/halo/internal/mount"
)

// ClaudeCmd mounts the union and launches claude inside it. Any arguments after
// the flags are passed through to claude verbatim.
type ClaudeCmd struct {
	Lite     bool     `xor:"engine" help:"no-FUSE fallback (files visible during session)."`
	FuseOnly bool     `name:"fuse-only" xor:"engine" help:"require the FUSE mount; abort instead of falling back to --lite."`
	Args     []string `arg:"" optional:"" passthrough:"" help:"arguments passed through to claude."`
}

func (c *ClaudeCmd) Run() error {
	ctx, err := load()
	if err != nil {
		return err
	}

	if c.Lite {
		return runExit(fallback.Run(ctx.repo, ctx.entry.Store, c.Args))
	}

	// Try FUSE first. Any failure — no engine present, or a mount that won't
	// come up — degrades to lite, unless --fuse-only pins us to FUSE, in which
	// case we abort with an actionable error rather than silently weakening the
	// invisibility guarantee.
	if err := mount.EngineAvailable(); err != nil {
		if c.FuseOnly {
			return fmt.Errorf("--fuse-only: FUSE engine unavailable: %w", err)
		}
		fmt.Fprintf(os.Stderr, "halo: FUSE unavailable (%v); falling back to --lite\n", err)
		return runExit(fallback.Run(ctx.repo, ctx.entry.Store, c.Args))
	}

	server, err := mount.Mount(ctx.repo, ctx.entry.Store, ctx.entry.Mount)
	if err != nil {
		if c.FuseOnly {
			return fmt.Errorf("--fuse-only: FUSE mount failed: %w", err)
		}
		fmt.Fprintf(os.Stderr, "halo: FUSE mount failed (%v); falling back to --lite\n", err)
		return runExit(fallback.Run(ctx.repo, ctx.entry.Store, c.Args))
	}
	// Ensure teardown on signal as well as normal exit.
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-stop
		_ = server.Unmount()
	}()
	defer server.Unmount()

	cmd := exec.Command("claude", c.Args...)
	cmd.Dir = ctx.entry.Mount
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	runErr := cmd.Run()
	// runExit may os.Exit on a nonzero claude exit, which bypasses the
	// deferred server.Unmount() and leaks the FUSE mount. Tear down
	// explicitly first. The defer remains a backstop for earlier returns;
	// a redundant second Unmount returns an already-ignored error.
	_ = server.Unmount()
	return runExit(runErr)
}

// runExit propagates a child process exit code instead of always returning 1.
func runExit(err error) error {
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		os.Exit(ee.ExitCode())
	}
	return err
}
