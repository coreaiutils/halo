---
title: Configuration & Paths
description: HALO_HOME, multi-agent state, and the registry format.
---

## Halo home

State lives under `~/.halo`, overridden by `HALO_HOME`:

```sh
HALO_HOME=/tmp/halo-test halo status
```

Agent-owned global skill directories live outside `HALO_HOME`, and Halo only
reads them: Claude uses `~/.claude/skills`; Codex uses `~/.agents/skills` and
`~/.codex/skills` (see [Skills](./skills.md)).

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
legacy Claude-only registration, and legacy `"kimi"` entries are ignored
(resolving to `["claude", "codex"]` if `"kimi"` was the sole entry). Registry
writes use a unique temporary file and rename; read-modify-write updates hold
`registry.lock`.

## Managed paths

| Agent | Store-backed paths | Virtual projections |
|---|---|---|
| Claude | `AGENTS.md`, `AGENTS.override.md`, `.agents/`, `CLAUDE.md`, `.claude/` | `CLAUDE.md` → `AGENTS.md`, `.claude/skills` → `.agents/skills` |
| Codex | `AGENTS.md`, `AGENTS.override.md`, `.agents/` | — |

Only root-level `AGENTS.md` and `AGENTS.override.md` are managed; nested
`AGENTS.md` files and project `.codex/` configuration, hooks, and rules remain
ordinary repository files. Enabled managed names are appended idempotently to
`.git/info/exclude` for standard Git working trees where `.git` is a directory
(worktrees and submodules where `.git` is a file are skipped; see
[Known limitations](../internals/routing-and-safety.md#known-limitations)).

## Environment

| Variable | Effect |
|---|---|
| `HALO_HOME` | Overrides halo-owned state. |
| `EDITOR` | Editor for `halo edit`, defaulting to `vi`. |
