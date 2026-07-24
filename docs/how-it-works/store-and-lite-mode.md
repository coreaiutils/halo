---
title: The Store & Lite Mode
description: Multi-agent store layout and the no-FUSE fallback.
---

# The Store & Lite Mode

## The store

Each registered repo has one source-of-truth directory under `~/.halo`:

```text
~/.halo/store/<repo-id>/
    CLAUDE.md
    .claude/...
    AGENTS.md
    AGENTS.override.md
    .agents/...
    .kimi/...
```

Only enabled agents' paths are managed. `halo init --agent claude|codex|kimi|all`
moves the selected surface after an all-or-nothing preflight and creates that
agent's starter independently when no native context exists. A repo can enable
additional agents later without replacing earlier context.

The shared store and mount deliberately expose every enabled agent's context
set. Claude, Codex, and Kimi each discover only their native guidance
automatically. Nested Codex `AGENTS.md` and project `.codex/` are not managed.

`halo edit` opens the entire store so every enabled context can be maintained together.

## `--lite` mode

When FUSE is unavailable, every launcher can use the symlink fallback:

```sh
halo claude --lite
halo codex --lite
halo kimi --lite
```

Lite mode reconciles stale halo links, symlinks every enabled agent's existing
store entry into the real repo, launches the selected executable there, and
removes its links on exit. Automatic fallback uses the same behavior.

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
