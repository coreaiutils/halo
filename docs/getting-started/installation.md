---
title: Installation
description: Install halo and its FUSE and desktop runtime dependencies.
---

## Requirements

- **Linux or macOS.** Halo builds and runs on both; Windows is unsupported.
- **A FUSE (Filesystem in Userspace) engine.** For the default (non-`--lite`)
  mode you need FUSE:
  - Linux: `fuse3` (provides `fusermount3`) or `fuse` (provides `fusermount`).
    Install with e.g. `sudo apt install fuse3`.
  - macOS: [macFUSE](https://osxfuse.github.io), via `brew install --cask macfuse`.
  - Without a FUSE engine you can still use
    [`--lite` mode](../how-it-works/store-and-lite-mode.md), which uses
    temporary symlinks instead.
- **Linux GTK 4.14+ for `halo ui` (optional).** The native desktop app
  ([`halo ui`](../reference/cli-commands.md#halo-ui)) dynamically loads
  `libgtk-4.so.1` on Linux (`libgtk-4-1` on Debian/Ubuntu, `gtk4` on
  Fedora/Arch; macOS uses native AppKit). CLI-only usage does not require GTK4.
- **Go 1.27.3+** (per `go.mod`; `mise.toml` pins `1.27.5`) to build from source.
- **The agent CLI you use** on your `PATH`: `claude`, `codex`, or any
  `AGENTS.md`-compatible CLI (launched via `halo run`).

Run [`halo doctor`](../reference/cli-commands.md#halo-doctor) at any time to
check the FUSE engine, agent executables, registered repos, and skill
references.

## With Homebrew (recommended)

On macOS and Linux you can install halo from the
[tap](https://github.com/coreaiutils/homebrew-tap):

```sh
brew install --cask coreaiutils/tap/halo
```

This installs the `halo` binary onto your `PATH`. On macOS you still need
macFUSE for the default mount mode (see Requirements above); `--lite` mode works
without it.

## Build from source

Clone the repository and build from the repo root (requires Go 1.27.3+):

```sh
git clone https://github.com/coreaiutils/halo.git
cd halo
go build -o ~/.local/bin/halo ./cmd/halo
```

Make sure `~/.local/bin` is on your `PATH` so `halo` can be invoked directly.

## Developing halo (with mise)

Not an install method: [mise](https://mise.jdx.dev) is only for working on
halo itself. It pins the Go toolchain (`1.27.5` in `mise.toml`) and wraps the
common dev tasks:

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
are on your `PATH`, the health of registered repos, and whether configured
skills are installed (`skills: ok` or `skills: N issue(s)`). If FUSE is not
available, halo will tell you `--lite` still works.
