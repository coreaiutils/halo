---
title: Configuration & Paths
description: HALO_HOME, multi-agent state, and the registry format.
---

## Halo home

State lives under `~/.halo`, overridden by `HALO_HOME`:

```sh
HALO_HOME=/tmp/halo-test halo status
```

Agent-owned global skill directories are intentionally outside `HALO_HOME`
and halo only reads them: Claude uses `~/.claude/skills`; Codex uses
`~/.agents/skills` and `~/.codex/skills`.

## Layout

```text
~/.halo/
    registry.json              repo/store/mount/enabled-agent index
    registry.lock              interprocess update lock
    store/<id>/                per-repo enabled-agent context
    mnt/<id>/                  shared union mountpoint
    log/<id>.log               detached mount log
    skills-global.json         Claude always-visible skills
    skills-rules.json          Claude project-selection rules
    skills-global-codex.json   Codex always-visible skills
    skills-rules-codex.json    Codex project-selection rules
    skills-settings/<id>.json  generated `claude --settings` file per repo
```

## Registry

Each entry contains:

| Field | Meaning |
|---|---|
| `id` | Readable repo slug plus path-derived hash. |
| `real_path` | Canonical absolute repository path. |
| `store` | Absolute context store path. |
| `mount` | Absolute union mountpoint. |
| `agents` | Enabled values in stable `claude`, `codex` order. |

The `agents` field is backward-compatible: a missing or empty value means a
legacy Claude-only registration. Registry writes use a unique temporary file
and rename; read-modify-write updates hold `registry.lock`.

## Managed paths

| Agent | Store-backed paths | Virtual projections |
|---|---|---|
| Claude | `AGENTS.md`, `AGENTS.override.md`, `.agents/`, `CLAUDE.md`, `.claude/` | `CLAUDE.md` → `AGENTS.md`, `.claude/skills` → `.agents/skills` |
| Codex | root `AGENTS.md`, root `AGENTS.override.md`, `.agents/` | — |

Nested `AGENTS.md` and project `.codex/` remain in the repository. Enabled
managed names are appended idempotently to `.git/info/exclude` for standard Git
working trees.

## Environment

| Variable | Effect |
|---|---|
| `HALO_HOME` | Overrides halo-owned state. |
| `EDITOR` | Editor for `halo edit`, defaulting to `vi`. |
