---
title: Installation
description: Install halo and its FUSE dependency.
---

## Requirements

- **Linux or macOS.** halo builds and runs on both; Windows is unsupported.
- **A FUSE engine.** For the default (non-`--lite`) mode you need FUSE:
  - Linux: `fuse3` (provides `fusermount3`) or `fuse` (provides `fusermount`).
    Install with e.g. `sudo apt install fuse3`.
  - macOS: [macFUSE](https://osxfuse.github.io), via `brew install --cask macfuse`.
  - Without a FUSE engine you can still use [`--lite` mode](../how-it-works/store-and-lite-mode.md),
    which uses symlinks instead.
- **Go** to build from source (the version is pinned in `mise.toml`).
- **The agent CLI you use** on your `PATH`: `claude`, `codex`, or any
  `AGENTS.md`-compatible CLI (launched via `halo run`).

Run [`halo doctor`](../reference/cli-commands.md#halo-doctor) at any time to
check the FUSE engine, all agent executables, and per-repo health.

## With Homebrew (recommended)

On macOS and Linux you can install halo from the
[tap](https://github.com/alexrios/homebrew-tap):

```sh
brew install alexrios/tap/halo
```

This installs the `halo` binary onto your `PATH`. On macOS you still need
macFUSE for the default mount mode (see Requirements above); `--lite` mode works
without it.

## Build from source

```sh
go build -o ~/.local/bin/halo ./cmd/halo
```

## Developing halo (with mise)

Not an install method: [mise](https://mise.jdx.dev) is only for working on
halo itself. It pins the Go toolchain and wraps the common dev tasks:

```sh
mise install        # install the pinned Go version (and tools)
mise run install    # build + install to ~/.local/bin/halo
mise tasks          # list all tasks (build, test, vet, lint, check, docs, ...)
```

The default build output for `mise run install` is `~/.local/bin/halo`
(override via the `BIN` variable in `mise.toml`).

## Verify

```sh
halo doctor
```

This reports whether a FUSE engine is available, whether `claude` and `codex`
are on your `PATH`, and the health of registered repos. If FUSE is
not available, halo will tell you `--lite` still works.
