---
title: Installation
description: Install Halo and check the Codex CLI.
---

## Requirements

- **Linux or macOS** with `codex` on `PATH`. The Codex App Server must support
  external skill roots and instruction injection. Check with `halo doctor`.
- **Git** for repository root detection and Git-aware skill filtering.
- **Linux GTK 4.14+ for `halo ui` (optional).** The native desktop app
  ([`halo ui`](../reference/cli-commands.md#halo-ui)) dynamically loads
  `libgtk-4.so.1` on Linux (`libgtk-4-1` on Debian/Ubuntu, `gtk4` on
  Fedora/Arch; macOS uses native AppKit). CLI-only usage does not require GTK4.
- **Go 1.27.3+** (per `go.mod`; `mise.toml` pins `1.27.5`) to build from source.

## With Homebrew (recommended)

On macOS and Linux you can install halo from the
[tap](https://github.com/coreaiutils/homebrew-tap):

```sh
brew install --cask coreaiutils/tap/halo
```

This installs the `halo` binary onto your `PATH`. Install the Codex CLI
separately if you plan to use `halo codex`.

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

Look for `native API:  ok`. This checks the installed CLI's schema without
opening a thread. See [Stores and sessions](../how-it-works/native-context.md).
