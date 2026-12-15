---
title: The Store & Lite Mode
description: Multi-agent store layout and the no-FUSE fallback.
---

## The store

Each registered repo has one source-of-truth directory under `~/.halo`:

```text
~/.halo/store/<repo-id>/
    AGENTS.md               # canonical guidance (single source of truth)
    AGENTS.override.md      # optional Codex override
    .agents/skills/...      # canonical skills
    .claude/...             # optional Claude-only settings/commands
```

`halo init` defaults to `--agent all` (Claude + Codex). Existing managed paths
are moved after an all-or-nothing preflight; a lone `CLAUDE.md` is normalized
to `store/AGENTS.md` automatically, and a single canonical `AGENTS.md` starter is
created when no guidance file exists yet.

The shared mount exposes the canonical store and projects `CLAUDE.md` →
`store/AGENTS.md` and `.claude/skills/` → `store/.agents/skills/` for Claude
Code (unless physical copies already exist in the store). Nested `AGENTS.md`
and project `.codex/` are not managed.

`halo edit` opens the entire store so every enabled context can be maintained together.

## `--lite` mode

When FUSE is unavailable, every launcher can use the symlink fallback:

```sh
halo claude --lite
halo codex --lite
halo run --lite -- kimi
```

Lite mode reconciles stale halo links, symlinks every enabled agent's existing
store entry and top-level projections (`CLAUDE.md` → `store/AGENTS.md`) into
the real repo, launches the selected executable there, and removes its links on
exit. Nested projections (`.claude/skills`) require FUSE. Automatic fallback
uses the same behavior.

The guarantee is weaker: enabled context files are visible to `ls`, editors,
and search tools for the duration of the session. Cleanup removes only symlinks
whose canonical target belongs to the repo's halo store; real files and foreign
symlinks are never removed.

## Choosing a mode

| | FUSE union (default) | `--lite` |
|---|---|---|
| Context visible in real repo | never | during the session |
| Requires FUSE | yes | no |
| Shared multi-agent view | yes | yes |
| Mechanism | in-process union mount | temporary symlinks |
