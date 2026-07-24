---
title: Quick Start
description: Register a repo and launch Claude Code or Codex through halo.
---

# Quick Start

Enable one agent or both:

```sh
cd ~/dev/labs/foo

halo init --agent all  # move both agents' root context into the store
halo edit              # edit the store in $EDITOR
halo claude            # launch Claude in the union view
halo codex             # or launch Codex in the same view
```

`halo init` defaults to `--agent claude` for compatibility. To add Codex to an
existing registration, run `halo init --agent codex`; halo preserves the
already-enabled Claude context and records both agents.

When the launched agent exits, the mount is torn down automatically and the
real repo remains untouched.

## What initialization manages

| Agent | Managed root paths | Starter |
|---|---|---|
| Claude | `CLAUDE.md`, `.claude/` | `CLAUDE.md` |
| Codex | `AGENTS.md`, `AGENTS.override.md`, `.agents/` | `AGENTS.md` |

Existing managed paths are moved into the store only after the entire selected
set passes collision and symlink preflight. The names are also added
idempotently to `<repo>/.git/info/exclude`.

Enabling another agent while a detached mount is active is refused; run
`halo umount`, repeat `halo init --agent ...`, then remount.

## Codex boundary

Halo manages only root Codex guidance plus `.agents/`. Nested `AGENTS.md` files
remain in the repo because their directory placement controls their scope.
Project `.codex/` configuration, hooks, and rules also remain ordinary repo
files and are never moved.

## Launch behavior

`halo claude` and `halo codex` set the child process working directory to the
union mount and pass trailing arguments through verbatim:

```sh
halo claude -- --resume
halo codex -- --full-auto
```

Both commands try FUSE first, automatically fall back to `--lite`, and accept
`--fuse-only` when a weaker fallback is unacceptable. In a repo with both
agents enabled, both context sets are visible in the shared session view; each
agent automatically loads its own native files.

## Checking state

```sh
halo status          # mounted state, enabled agents, and store path
halo doctor          # FUSE, claude/codex executables, repos, and skills
```

To leave the shared union view running independently:

```sh
halo mount
halo umount
```
