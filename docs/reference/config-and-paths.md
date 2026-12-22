---
title: Configuration & Paths
description: HALO_HOME, canonical context, and the registry format.
---

## Halo home

State lives under `~/.halo`, overridden by `HALO_HOME`:

```sh
HALO_HOME=/tmp/halo-test halo status
```

Halo reads global Codex skills from `~/.agents/skills` and `~/.codex/skills`.
See [Skills](./skills.md).

## Layout

```text
~/.halo/
    registry.json              repositories, stores and agent registrations
    registry.lock              interprocess lock for registry and global skill updates
    store/<id>/                canonical project context
    native/<id>/codex/         private snapshots for session resume
    skills-global-codex.json   Codex always-visible skills
    skills-rules-codex.json    Codex project-selection rules
```

## Registry

The registry records the following fields.

| Field | Meaning |
|---|---|
| `id` | Readable repo slug plus path-derived hash. |
| `real_path` | Canonical absolute repository path. |
| `store` | Absolute context store path. |
| `stores` | Optional list of ordered sources including the primary store. |
| `conflict_policy` | `block` by default, or `append` for Markdown. |
| `agents` | New registrations use `["codex"]`. |

Older entries with a missing agent list or a retired agent resolve to Codex.
Reading an entry leaves the registry, existing files and Git exclusions
unchanged. Running `halo init` again saves the canonical registration.
Registry updates hold `registry.lock` and rename a temporary file into place.

## Managed paths

Halo manages `AGENTS.md`, `AGENTS.override.md` and `.agents/` at the repository root.
Nested `AGENTS.md` files and project `.codex/` configuration, hooks and rules
remain ordinary repository files. Halo leaves `.git/info/exclude` unchanged.
Previously installed rules may still hide a file created at a reserved path.
See [Session safety](../internals/routing-and-safety.md#root-collisions).

## Environment

| Variable | Effect |
|---|---|
| `HALO_HOME` | Overrides halo-owned state. |
| `EDITOR` | Editor for `halo edit`, defaulting to `vi`. |
