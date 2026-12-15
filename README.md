# halo

Keep AI-agent context files (`AGENTS.md`, `AGENTS.override.md`, `.agents/`, and
projected `CLAUDE.md` / `.claude/`) **out of your repository entirely** while
Claude Code, Codex, and any `AGENTS.md`-compatible CLI still see them during
development. In the default FUSE (Filesystem in Userspace) mode, there is no
clutter in `ls`, the IDE file tree, fuzzy finders, `grep`, or `git status`,
even mid-session.

## Canonical context, projected per agent

The files cannot be both "invisible to me" and "visible to the agent" in the same
directory. By default, Halo keeps canonical context (`AGENTS.md` and
`.agents/`) in the store and projects Claude's paths automatically in the FUSE
union:

```text
~/.halo/store/<repo-id>/      Canonical AI context (single source of truth)
    AGENTS.md
    AGENTS.override.md        (optional)
    .agents/skills/...
    .claude/...               (optional: Claude-only settings/commands)
        │  unioned via in-process FUSE with
        ▼
~/dev/labs/foo/               your real repo (no AI context files)
        │  presented at
        ▼
~/.halo/mnt/<repo-id>/        what `halo claude` / `halo codex` / `halo run` runs inside
    src/ ...        → real repo (read/write passthrough)
    AGENTS.md       → store/AGENTS.md
    .agents/        → store/.agents/
    CLAUDE.md       → virtual projection of store/AGENTS.md (unless store/CLAUDE.md exists)
    .claude/skills/ → virtual projection of store/.agents/skills/
```

You, your editor, and Git use the **real repo** and never see the AI files.
Claude Code, Codex, and any other CLI agent run against the **mount**, where
canonical files exist natively and Claude's paths are projected transparently.
Writes route back to whichever branch owns the parent directory (no copy-back
daemon), and a one-time entry in `<repo>/.git/info/exclude` keeps `git status`
clean inside the mount — see
[The Union Mount](docs/how-it-works/union-mount.md) for the full read/write
routing rules.

## Install

With [Homebrew](https://brew.sh) (macOS and Linux):

```sh
brew install --cask coreaiutils/tap/halo
```

Or build from source (requires Go 1.27.3+ and `~/.local/bin` on `PATH`):

```sh
git clone https://github.com/coreaiutils/halo.git
cd halo
go build -o ~/.local/bin/halo ./cmd/halo
```

Requires a FUSE engine (`fuse3`/`fuse` on Linux, macFUSE on macOS) for the
default mount mode; `--lite` mode works without FUSE. Running `halo ui` on
Linux requires GTK 4.14+ (`libgtk-4.so.1`). See
[Installation](docs/getting-started/installation.md) for full requirements and
`mise` contributor tasks.

## Use

```sh
cd ~/dev/labs/foo
halo init              # register repo with canonical AGENTS.md (enables claude + codex)
halo edit              # open the repo's store directory in $EDITOR
halo claude            # mount the union and launch Claude (sees CLAUDE.md -> AGENTS.md)
halo codex             # or launch Codex in the same union view
halo run -- kimi       # or launch any other AGENTS.md-compatible CLI
halo ui                # or open the native desktop app
```

Pass `--` before forwarded agent flags (e.g. `halo claude -- --resume`) so
`halo` does not parse them. When the launched agent exits, the mount is torn
down automatically and no AI context files remain in your repo directory.

Other commands: `halo status` (`halo ls`), `halo doctor`, `halo mount` /
`halo umount` (`halo unmount`), and `halo skills` (per-repo skill filtering).
See [CLI Commands](docs/reference/cli-commands.md) for the full command and
flag reference, and [Quick Start](docs/getting-started/quick-start.md) for
onboarding details.

## Share context across repositories

After `halo init`, use **Settings** in `halo ui` or run these commands in the repository.
Choose existing directories containing only the context to expose.

```sh
halo store policy append
halo store add ~/context/team
halo store add ~/context/personal
halo store list
halo store reorder 2 3 1
```

This reads team, personal and repository Markdown in that order. The default
`block` policy rejects duplicate files. `append` combines only matching
`.md` paths. Both policies merge directories recursively.

Multiple stores require FUSE. Their files are read-only in the mount.
Edit originals in their source directories. Repository code stays writable.
See [store commands](docs/reference/cli-commands.md#halo-store) for details.

## Desktop UI (`halo ui`)

Run `halo ui` to manage registered repositories, mount/unmount FUSE sessions,
edit canonical `AGENTS.md` files, inspect store contents and projections,
toggle per-repo skills, and run `halo doctor` checks from a native desktop app:

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/halo-ui-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/halo-ui-light.png">
  <img alt="Halo desktop UI showing managed repositories, active FUSE mount status, locations, agents, and Claude projections" src="docs/assets/halo-ui-light.png">
</picture>

## `--lite` mode (single store only)

For locked-down machines or CI, `--lite` symlinks the store's managed entries
and top-level projections (`CLAUDE.md` → `store/AGENTS.md`) into the repo for
the session and cleans them on exit. Files are visible in the repo while the
session runs, and nested projections (`.claude/skills`) require FUSE.

`halo claude`, `halo codex`, and `halo run` fall back to `--lite` automatically
when FUSE is unavailable or mounting fails (bounded by a 10s mount timeout);
pass `--fuse-only` to abort instead. See
[Store & Lite Mode](docs/how-it-works/store-and-lite-mode.md) for trade-offs
and `halo init` normalization rules.

## State and scope

Halo stores its registry, per-repo stores, mountpoints, detached-mount logs,
and skill configuration under `~/.halo` (override with `HALO_HOME`). Nested
`AGENTS.md` files and project `.codex/` directories remain in the repository.
See [Configuration & Paths](docs/reference/config-and-paths.md) for the full
state layout and managed-paths matrix, and [Skills](docs/reference/skills.md)
for per-repo skill filtering.

## Documentation

The full documentation lives in the [Blume](https://useblume.dev) site,
published at **<https://alexrios.github.io/halo/>** (source under
[`docs/`](docs/)):

- [Installation](docs/getting-started/installation.md) & [Quick Start](docs/getting-started/quick-start.md)
- [The Union Mount](docs/how-it-works/union-mount.md) & [Store & Lite Mode](docs/how-it-works/store-and-lite-mode.md)
- [CLI Commands](docs/reference/cli-commands.md), [Configuration & Paths](docs/reference/config-and-paths.md), & [Skills](docs/reference/skills.md)
- [Routing, Resolution & Safety](docs/internals/routing-and-safety.md)

Build and preview locally with `mise run docs` / `mise run docs:serve`.
