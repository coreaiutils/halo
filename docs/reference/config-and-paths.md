---
title: Configuration & Paths
description: HALO_HOME, multi-agent state, and the registry format.
---

# Configuration & Paths

## Halo home

State lives under `~/.halo`, overridden by `HALO_HOME`:

```sh
HALO_HOME=/tmp/halo-test halo status
```

Agent-owned global skill directories are intentionally outside `HALO_HOME`:
Claude uses `~/.claude/skills`; Codex uses `~/.agents/skills`; Kimi uses
`~/.kimi/skills`.

## Layout

```text
~/.halo/
    registry.json              repo/store/mount/enabled-agent index
    registry.lock              interprocess update lock
    store/<id>/                per-repo enabled-agent context
    mnt/<id>/                  shared union mountpoint
    log/<id>.log               detached mount log
    skills-library/            shared skill content
    skills-library/.trash/     most recently soft-removed skills
    skills-global.json         Claude global set
    skills-rules.json          Claude project-selection rules
    skills-global-codex.json   Codex global set
    skills-rules-codex.json    Codex project-selection rules
    skills-global-kimi.json    Kimi global set
    skills-rules-kimi.json     Kimi project-selection rules
    skills-lastop.json         one-step skills undo record
```

## Registry

Each entry contains:

| Field | Meaning |
|---|---|
| `id` | Readable repo slug plus path-derived hash. |
| `real_path` | Canonical absolute repository path. |
| `store` | Absolute context store path. |
| `mount` | Absolute union mountpoint. |
| `agents` | Enabled values in stable `claude`, `codex`, `kimi` order. |

The `agents` field is backward-compatible: a missing or empty value means a
legacy Claude-only registration. Registry writes use a unique temporary file
and rename; read-modify-write updates hold `registry.lock`.

## Managed paths

| Agent | Store-backed paths |
|---|---|
| Claude | `CLAUDE.md`, `.claude/` |
| Codex | root `AGENTS.md`, root `AGENTS.override.md`, `.agents/` |
| Kimi | root `AGENTS.md`, `.kimi/` |

Nested `AGENTS.md` and project `.codex/` remain in the repository. Enabled
managed names are appended idempotently to `.git/info/exclude` for standard Git
working trees.

## Environment

| Variable | Effect |
|---|---|
| `HALO_HOME` | Overrides halo-owned state. |
| `EDITOR` | Editor for `halo edit`, defaulting to `vi`. |
