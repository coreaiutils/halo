---
title: The Union Mount
description: How halo presents a single directory that unions the repo and the store.
---

Halo presents a single directory that is the **union** of two backing branches:

- **repo**: your real repository, read/write passthrough.
- **store**: the canonical context (`AGENTS.md`, `AGENTS.override.md`, `.agents/`)
  plus optional agent-specific files (`.claude/`) under `~/.halo`. When Claude
  is enabled, `CLAUDE.md` is projected from `store/AGENTS.md` and `.claude/skills/`
  from `store/.agents/skills/` unless physical copies already exist in the store.

The union is served by an in-process FUSE (Filesystem in Userspace) filesystem
built on [go-fuse](https://github.com/hanwen/go-fuse). Nothing is copied between
the two branches; the filesystem decides, per operation, which branch to act on.

## Reads prefer the store

When resolving an **existing** path, Halo checks the physical store first, then
active virtual projections into the store, and finally the real repo. Because
the AI files live only in the store, they always win, and everything else falls
through to the real repo. When a nested projection such as `.claude/skills` is
active and `store/.claude/` does not physically exist, Halo also synthesizes
`.claude/` as a virtual intermediate directory.

```text
resolve("AGENTS.md")          → store/AGENTS.md            (only in store)
resolve("CLAUDE.md")          → store/AGENTS.md            (virtual projection; physical store/CLAUDE.md wins if present)
resolve(".claude/skills/foo") → store/.agents/skills/foo   (virtual projection)
resolve("src/main.go")        → repo/src/main.go           (only in repo)
resolve("README.md")          → repo/README.md             (only in repo)
```

A directory listing (`readdir`) on a projected directory (such as
`.claude/skills/`) lists its canonical store target (`store/.agents/skills/`)
directly. For all other directories, `readdir` merges store and repo (with the
store winning on name collisions) and appends any synthetic virtual entries
needed by active projections (such as `CLAUDE.md` or a virtual `.claude/`).

## Writes are path-preserving

There is **no copy-back daemon**. Writes to projected paths follow the active
projection into the canonical store, and newly created entries land in whichever
branch owns their visible parent directory:

| Agent action | Lands in | Why |
|---|---|---|
| edit `src/main.go` | real repo | parent `src/` is in the repo |
| edit `AGENTS.md` | store (`store/AGENTS.md`) | lives in the store |
| edit projected `CLAUDE.md` | store (`store/AGENTS.md`) | active projection routes writes to `AGENTS.md` |
| create `.agents/skills/x/SKILL.md` | store (`store/.agents/skills/x/SKILL.md`) | parent `.agents/` is in the store |
| create `.claude/skills/x/SKILL.md` | store (`store/.agents/skills/x/SKILL.md`) | active projection routes writes to `.agents/skills/` |
| create `.claude/settings.json` or `.claude/commands/x.md` | store (`store/.claude/...`) | virtual `.claude/` is materialized in the store on first write |
| create a new top-level non-managed file | real repo | the shared root prefers the repo for non-managed names |

The formal routing rules, projection error codes, and shadowed-directory
behavior are in [Routing, Resolution & Safety](../internals/routing-and-safety.md).

## Why FUSE

Because the union is a real filesystem, the agent's tools (`cat`, editors,
`grep`, `git`, build systems) all work unmodified against the mount. Your own
tools, pointed at the real repo, never see the AI files. The two views are
separate directories backed by the same project.

## Keeping Git clean

`halo init` adds the managed names to `<repo>/.git/info/exclude` (idempotently),
so even if the agent runs `git` *inside the mount*, the AI files do not show up
as untracked changes. This applies to standard Git working trees where `.git` is
a directory; it is a no-op outside Git or in worktrees and submodules where
`.git` is a file (see [Known limitations](../internals/routing-and-safety.md#known-limitations)).

## Lifecycle

`halo claude`, `halo codex`, and `halo run` mount, run their executable in the
mount, and unmount on exit, wired to both normal return and signals. `halo mount`
instead launches a **detached** server (via a hidden `__serve` subcommand) that
keeps serving until `halo umount`. The detached parent waits for the child to
signal readiness over a pipe before reporting success; see
[Mount readiness and timeouts](../internals/routing-and-safety.md#mount-readiness-and-timeouts)
for the exact timeout bounds.
