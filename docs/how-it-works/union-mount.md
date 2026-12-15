---
title: The Union Mount
description: How halo presents a single directory that unions the repo and the store.
---

halo presents a single directory that is the **union** of two backing branches:

- **repo**: your real repository, read/write passthrough.
- **store**: the canonical context (`AGENTS.md`, `AGENTS.override.md`, `.agents/`)
  plus optional agent-specific files (`.claude/`) under `~/.halo`. When Claude
  is enabled, `CLAUDE.md` is projected from `store/AGENTS.md` and `.claude/skills/`
  from `store/.agents/skills/` unless physical copies already exist in the store.

The union is served by an in-process FUSE filesystem (built on
[go-fuse](https://github.com/hanwen/go-fuse)). Nothing is copied between the two
branches; the filesystem just decides, per operation, which branch to act on.

## Reads prefer the store

When resolving an **existing** path, halo checks the store first, then the repo.
Because the AI files live only in the store, they always win, and everything
else falls through to the real repo.

```
resolve("CLAUDE.md")      → store/CLAUDE.md      (only in store)
resolve("AGENTS.md")      → store/AGENTS.md      (only in store)
resolve("src/main.go")    → repo/src/main.go     (only in repo)
resolve("README.md")      → repo/README.md       (only in repo)
```

A directory listing (`readdir`) merges both branches, with the store taking
precedence on name collisions, matching the resolution rule.

## Writes are path-preserving

There is **no copy-back daemon**. A newly created entry lands in whichever branch
owns its parent directory, so files stay where they logically belong:

| Agent action | Lands in | Why |
|---|---|---|
| edit `src/main.go` | real repo | parent `src/` is in the repo |
| edit `CLAUDE.md` | store | lives only in the store |
| create `.claude/commands/x.md` | store | parent `.claude/` is in the store |
| edit `AGENTS.md` | store | lives only in the store |
| create `.agents/skills/x/SKILL.md` | store | parent `.agents/` is in the store |
| create a new top-level file | real repo | the shared root resolves repo-first |

The precise routing rule, including how shadowed directories are handled, is in
[Routing, Resolution & Safety](../internals/routing-and-safety.md).

## Why FUSE

Because the union is a real filesystem, the agent's tools (`cat`, editors,
`grep`, `git`, build systems) all work unmodified against the mount. Your own
tools, pointed at the real repo, never see the AI files. The two views are
genuinely separate directories backed by the same project.

## Keeping git clean

`halo init` adds the managed names to `<repo>/.git/info/exclude` (idempotently),
so even if the agent runs `git` *inside the mount*, the AI files do not show up
as untracked changes. This is a no-op when the repo is not a git working tree.

## Lifecycle

`halo claude`, `halo codex`, and `halo run` mount, run their executable in the
mount, and unmount on exit, wired to both normal return and signals. `halo mount`
instead launches a **detached** server (via a hidden `__serve` subcommand) that
keeps serving until `halo umount`. The detached parent waits for the child to
signal readiness over a pipe before reporting success.
