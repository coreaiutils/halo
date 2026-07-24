---
title: CLI Commands
description: Every halo command, in full.
---

# CLI Commands

Every command operates on the repo containing the current directory, resolved
to its Git top-level or to the directory itself outside Git.

| Command | Purpose |
|---|---|
| `halo init` | Register the repo and enable Claude, Codex, Kimi, or all. |
| `halo claude` | Mount and launch `claude`. |
| `halo codex` | Mount and launch `codex`. |
| `halo kimi` | Mount and launch `kimi`. |
| `halo mount` / `halo umount` | Start or stop a detached shared mount. |
| `halo edit` | Open the repo's context store. |
| `halo status` | Show mount state, enabled agents, and store paths. |
| `halo doctor` | Check FUSE, executables, repos, and skills. |
| `halo skills` | Manage the shared skills library and agent-specific sets. |

## `halo init`

```sh
halo init                         # defaults to Claude
halo init --agent codex
halo init --agent kimi
halo init --agent all
```

`--agent` accepts `claude`, `codex`, `kimi`, or `all`. Existing selected-agent
paths are moved into the store after an all-or-nothing preflight; native starter
guidance is created independently when needed. Re-running with another agent
adds it to the registry. Existing registry entries without an `agents` field
remain Claude-only.

Halo refuses a collision between repo and store, a managed repo symlink, or an
agent-set change while the repo is mounted.

## `halo claude`, `halo codex`, and `halo kimi`

All three commands use the same lifecycle and forward arguments verbatim:

```sh
halo claude
halo claude -- --resume
halo codex
halo codex -- --full-auto
halo kimi
halo kimi -- --agent okabe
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
- whether `claude`, `codex`, and `kimi` are on `PATH`;
- enabled agents, store health, and mount state per repo;
- missing library skills referenced by any agent's global set or rules.

## `halo skills`

See [Skills](./skills.md). Subcommands are `migrate`, `global add`,
`global remove`, `list`, and `remove`. Every mutating one of those (all but
`list`) also has its own scoped `undo` child, e.g. `halo skills migrate undo`.
