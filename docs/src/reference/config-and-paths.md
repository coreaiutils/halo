# Configuration & Paths

## halo home

All halo state lives under `~/.halo`. Override the location with the `HALO_HOME`
environment variable (useful for tests and isolated setups):

```sh
HALO_HOME=/tmp/halo-test halo status
```

One exception: `halo skills migrate` always moves the real
`~/.claude/skills` (Claude Code's directory, not halo's), regardless of
`HALO_HOME` — see [Skills](./skills.md#halo-skills-undo) for why, and for
`halo skills undo` as the safety net.

## Layout

```
~/.halo/
    registry.json        real-path ↔ id ↔ store ↔ mount index
    registry.lock        flock target guarding registry updates
    store/<id>/          per-repo AI context (CLAUDE.md, .claude/)
    mnt/<id>/            per-repo mountpoint
    log/<id>.log         logs from a detached `halo mount`
    skills-library/          migrated skill directories (see Skills reference)
    skills-library/.trash/   soft-deleted skills, pending `halo skills undo`
    skills-global.json       skill names symlinked into ~/.claude/skills
    skills-rules.json        repo-signal -> skill-name rules for per-repo selection
    skills-lastop.json       the one mutating skills command `halo skills undo` can reverse
```

### `registry.json`

The on-disk index of managed repos, keyed by repo id. Each entry records:

| Field | Meaning |
|---|---|
| `id` | stable slug + short hash derived from the repo's real path |
| `real_path` | canonical absolute path of the repo |
| `store` | absolute path of the AI-context store |
| `mount` | absolute path of the union mountpoint |

The registry is written atomically (unique temp file + rename). Updates that
read-modify-write the registry take an exclusive `flock` on `registry.lock`, so
concurrent `halo` processes can't lose each other's changes.

### Repo id

The id is derived from the repo's canonical root path: a readable basename slug
plus a short SHA-256 hash, so two distinct repos with the same basename never
collide on the same store or mountpoint.

## Environment variables

| Variable | Used by | Effect |
|---|---|---|
| `HALO_HOME` | all commands | Override the `~/.halo` state directory. |
| `EDITOR` | `halo edit` | Editor to open the store with (falls back to `vi`). |

## Git integration

`halo init` appends the managed names (`CLAUDE.md`, `.claude`) to
`<repo>/.git/info/exclude`, idempotently, so the union view stays git-clean even
if the agent runs `git` inside the mount. This is skipped when the repo is not a
standard git working tree.
