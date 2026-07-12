# halo

Keep AI-agent context files (`CLAUDE.md`, `.claude/`) **out of your repository
entirely** while Claude Code still sees them during development. No clutter in
`ls`, the IDE file tree, fuzzy finders, `grep`, or `git status`, even mid-session.

## The idea: two views, one project

The files cannot be both "invisible to me" and "visible to the agent" in the same
directory. So halo gives you two paths over the same project:

```
~/.halo/store/<repo-id>/      AI context lives here (the source of truth)
    CLAUDE.md
    .claude/...
        │  unioned via in-process FUSE with
        ▼
~/dev/labs/foo/               your real repo (pristine, never touched)
        │  presented at
        ▼
~/.halo/mnt/<repo-id>/        what `halo claude` runs inside
    src/ ...      → real repo (read/write passthrough)
    CLAUDE.md     → store
    .claude/      → store
```

You, your editor, and `git` use the **real repo** and never see the AI files.
Claude runs against the **mount**, where they transparently exist.

### Write routing (no copy-back daemon)

The union routes writes by which branch owns the parent directory:

| Agent action | Lands in |
|---|---|
| edit `src/main.go` | real repo (parent `src/` is there) |
| edit `CLAUDE.md` | store (lives only there) |
| create `.claude/commands/x.md` | store (parent `.claude/` is there) |
| create a new top-level file | real repo (root resolves repo-first) |

A one-time entry in `<repo>/.git/info/exclude` keeps `git status` clean even if
the agent runs git inside the mount.

## Install

With [Homebrew](https://brew.sh) (macOS and Linux):

```sh
brew install alexrios/tap/halo
```

Or build from source:

```sh
go build -o ~/.local/bin/halo ./cmd/halo
```

Or, with [mise](https://mise.jdx.dev) (pins the Go toolchain and wraps the build):

```sh
mise install        # install the pinned Go version
mise run install    # build + install to ~/.local/bin/halo
mise tasks          # list all tasks (build, test, vet, fmt, check, ...)
```

Requires a FUSE engine: `fuse3` on Linux, macFUSE on macOS. Without one, use
`--lite` (see below).

## Documentation

The full documentation lives in the mdbook, published at
**<https://alexrios.github.io/halo/>** (source under [`docs/`](docs/src/SUMMARY.md)):
getting started, how the union mount works, the CLI reference, and the routing &
safety internals. Build and read it locally:

```sh
mise run docs        # build to docs/book/
mise run docs:serve  # live-reload preview at http://localhost:3000
```

## Use

```sh
cd ~/dev/labs/foo
halo init            # registers the repo; moves any existing CLAUDE.md/.claude
                     # into the store so the repo tree is clean
halo edit            # write your repo-specific context in $EDITOR
halo claude          # mount the union and launch Claude inside it
```

When `halo claude` exits, the mount is torn down automatically. Your repo
directory was never modified.

### Commands

| Command | Purpose |
|---|---|
| `halo init` | register repo, move existing AI files into the store, seed `.git/info/exclude` |
| `halo claude [args]` | mount + launch claude in the mount (auto-falls back to `--lite` if FUSE is unavailable or the mount fails) |
| `halo claude --lite` | force the no-FUSE fallback |
| `halo claude --fuse-only` | require the FUSE mount; abort instead of falling back to `--lite` |
| `halo mount` / `halo umount` | leave a mount running / tear it down |
| `halo edit` | open the store in `$EDITOR` |
| `halo status` | list managed repos and mount state |
| `halo doctor` | check FUSE engine, claude, per-repo health, skills-library integrity |
| `halo skills ...` | manage a shared skills library and project a curated subset into each repo ([docs](docs/src/reference/skills.md)) |

## `--lite` mode (no FUSE)

For locked-down machines or CI: halo symlinks the store files into the repo for
the session and removes them on exit (leftovers from a crash are cleaned on the
next run). **Weaker guarantee**: the files are visible in the repo *while the
session runs*. halo prints a warning when this mode is active.

`halo claude` enters this mode automatically when no FUSE engine is present or
the mount fails to come up (a wedged mount is bounded by a short timeout rather
than hanging). To keep the strong invisibility guarantee and never silently
degrade, pass `--fuse-only`: halo then aborts with an error instead of falling
back.

## State

Everything lives under `~/.halo` (override with `HALO_HOME`):

```
~/.halo/registry.json   real-path ↔ id ↔ store ↔ mount
~/.halo/store/<id>/      per-repo AI context
~/.halo/mnt/<id>/        mountpoint
~/.halo/log/<id>.log     detached-mount logs
```
