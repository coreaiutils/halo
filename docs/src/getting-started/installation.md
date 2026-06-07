# Installation

## Requirements

- **Linux.** halo is Linux-only for now. The repository contains a macFUSE
  detection path, but the package does not yet build for macOS — treat macOS and
  Windows as unsupported.
- **A FUSE engine.** For the default (non-`--lite`) mode you need FUSE:
  - Linux: `fuse3` (provides `fusermount3`) or `fuse` (provides `fusermount`).
    Install with e.g. `sudo apt install fuse3`.
  - Without a FUSE engine you can still use [`--lite` mode](./store-and-lite-mode.md),
    which uses symlinks instead.
- **Go** to build from source (the version is pinned in `mise.toml`).
- **`claude`** on your `PATH` — `halo claude` launches it inside the mount.

Run [`halo doctor`](../reference/cli-commands.md#halo-doctor) at any time to
check the FUSE engine, `claude`, and per-repo health.

## Build from source

```sh
go build -o ~/.local/bin/halo ./cmd/halo
```

## With mise (recommended)

[mise](https://mise.jdx.dev) pins the Go toolchain and wraps the common tasks:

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

This reports whether a FUSE engine is available, whether `claude` is on your
`PATH`, and the health of any repos you have already registered. If FUSE is not
available, halo will tell you `--lite` still works.
