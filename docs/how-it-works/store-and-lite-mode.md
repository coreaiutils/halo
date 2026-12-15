---
title: The Store & Lite Mode
description: Multi-agent store layout and the no-FUSE fallback.
---

## The store

Each registered repo starts with a primary directory under `~/.halo`:

```text
~/.halo/store/<repo-id>/
    AGENTS.md               # canonical guidance (single source of truth)
    AGENTS.override.md      # optional Codex override
    .agents/skills/...      # canonical skills
    .claude/...             # optional Claude-only settings/commands
```

`halo init` defaults to `--agent all` (Claude + Codex). Existing managed paths
are moved after an all-or-nothing
[preflight](../internals/routing-and-safety.md#atomic-initialization); a lone
`CLAUDE.md` is normalized to `store/AGENTS.md` automatically, and a single
canonical `AGENTS.md` starter is created when no guidance file exists yet.

The shared mount exposes the canonical store and projects `CLAUDE.md` →
`store/AGENTS.md` and `.claude/skills/` → `store/.agents/skills/` for Claude
Code (unless physical copies already exist in the store). See
[Configuration & Paths](../reference/config-and-paths.md#managed-paths) for the
full managed-paths matrix and Codex scope boundaries.

`halo edit` opens the entire store directory in `$EDITOR` so every enabled
context can be maintained together.

## Multiple stores

The registry retains `store` as the primary directory. Optional `stores` lists
absolute directories in reading order, including the primary. The optional
`conflict_policy` defaults to `block`. Older entries retain single-store behavior.

Halo checks all relative paths on configuration changes and at mount time.
Directories merge recursively. File/directory collisions always fail. With
`append`, regular files sharing a Markdown path (`.md`, case insensitive)
appear as one virtual file with one blank line between contributions.
The physical context takes precedence over projections, then the repository.
Claude projections use the combined context.

Use dedicated context directories. The entire tree is exposed. Multiple
stores must be disjoint from one another, the repository and its mount.
Symlinks and special files inside these stores are rejected. Remount after
adding, moving or deleting files. Reopening a combined document reads its
current source contents. Edit the originals directly outside the mount.

With multiple stores Halo requires FUSE and refuses automatic or explicit
lite mode. Detaching the last additional store restores single-store writes
and lite support.

## `--lite` mode

When FUSE is unavailable, every launcher (`halo claude`, `halo codex`,
`halo run`) can use the symlink fallback—either explicitly with `--lite` or
automatically when FUSE cannot mount. Pass `--fuse-only` to abort instead of
falling back to `--lite` (see
[CLI Commands](../reference/cli-commands.md)).

```sh
halo claude --lite
halo codex --lite
halo run --lite -- kimi
```

`--lite` mode reconciles stale Halo links, symlinks every enabled agent's
existing store entry and top-level projections (`CLAUDE.md` → `store/AGENTS.md`)
into the real repo (refusing to overwrite any existing repo entry), launches the
selected executable there, and removes its links on exit.

Key trade-offs in `--lite` mode:

- **Visible during the session:** enabled context files appear in `ls`, editors,
  and search tools while the session runs.
- **Nested projections require FUSE:** `--lite` skips `.claude/skills` →
  `.agents/skills` with a stderr warning, so repo-local skills in
  `store/.agents/skills/` are invisible to Claude Code in `--lite` mode unless
  physically present in `store/.claude/skills/`.
- **Single-session only:** `--lite` has no session lock or refcount, so running
  two `--lite` sessions on the same repo concurrently causes startup
  reconciliation or the first exiting session to remove symlinks out from under
  the other.
- **Crash cleanup:** `--lite` does not trap `SIGINT`/`SIGTERM` for teardown, and
  `halo umount` does not remove `--lite` symlinks; any links left behind by a
  crash are cleaned up on the next `--lite` run.

Cleanup removes only symlinks whose canonical target belongs to the repo's Halo
store; real files and foreign symlinks are never removed (see
[Lite-mode cleanup](../internals/routing-and-safety.md#lite-mode-cleanup)).

## Choosing a mode

| Aspect | FUSE union (default) | `--lite` |
|---|---|---|
| Context visible in real repo | never | during the session |
| Requires FUSE | yes | no |
| Shared multi-agent view | yes | yes (top-level only) |
| Projections | `CLAUDE.md` and `.claude/skills/` | `CLAUDE.md` only (nested `.claude/skills/` requires FUSE) |
| Concurrent sessions on same repo | supported | unsupported (no lock/refcount) |
| Mechanism | in-process union mount | temporary symlinks |
