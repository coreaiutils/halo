---
title: CLI Commands
description: Every halo command, in full.
---

Every command operates on the repo containing the current directory, resolved
to its Git top-level or to the directory itself outside Git.

| Command | Purpose |
|---|---|
| `halo init` | Register the repo with canonical context (default: Claude + Codex). |
| `halo claude` | Mount and launch `claude`. |
| `halo codex` | Mount and launch `codex`. |
| `halo run` | Mount and launch any CLI agent or command inside the mounted repo. |
| `halo mount` / `halo umount` | Start or stop a detached shared mount. |
| `halo edit` | Open the repo's context store. |
| `halo status` | Show mount state, enabled agents, and store paths. |
| `halo doctor` | Check FUSE, executables, repos, and skills. |
| `halo skills` | Choose which skills Claude and Codex see per repo. |

## `halo init`

```sh
halo init                         # defaults to all (Claude + Codex)
halo init --agent claude
halo init --agent codex
```

`--agent` accepts `claude`, `codex`, or `all`. Existing managed paths are moved
into the store after an all-or-nothing preflight; a lone `CLAUDE.md` is
normalized to `store/AGENTS.md`, and a single canonical `AGENTS.md` starter is
created when no guidance file exists yet. Existing registry entries without an
`agents` field remain Claude-only.

Halo refuses a collision between repo and store, a managed repo symlink, or an
agent-set change while the repo is mounted.

## `halo claude`, `halo codex`, and `halo run`

All three commands use the same lifecycle and forward arguments verbatim:

```sh
halo claude
halo claude -- --resume
halo codex
halo codex -- --full-auto
halo run -- kimi --agent okabe
```

| Flag | Meaning |
|---|---|
| `--lite` | Force temporary repo symlinks instead of FUSE. |
| `--fuse-only` | Abort when FUSE is unavailable or mounting fails. |

Without either flag, halo attempts FUSE and falls back to lite mode. The child
runs in the union view, its exit status is propagated, and the mount or links
are cleaned on return and signals. Launching an agent not enabled for the repo
returns an actionable `halo init --agent ...` error.

## `halo mount` / `halo umount`

`halo mount` starts a detached FUSE server exposing every enabled agent's
context. It waits for a readiness signal before reporting success.
`halo umount` (alias `unmount`) tears it down.

## `halo edit`

Opens the current repo's store directory in `$EDITOR`, falling back to `vi`.

## `halo status`

Lists every repo with `idle`/`mounted` state, enabled agents, and store path.
Alias: `halo ls`.

## `halo doctor`

Reports:

- FUSE availability;
- whether `claude` and `codex` are on `PATH`;
- enabled agents, store health, and mount state per repo;
- skills named by any agent's global set or rules that aren't installed.

## `halo skills`

See [Skills](./skills.md). Subcommands are `global add`, `global remove`, and
`list`.
