---
title: CLI Commands
description: Every halo command, in full.
---

Repo-scoped commands (`init`, `claude`, `codex`, `run`, `mount`, `umount`,
`edit`, `store`, and the per-repo section of `skills list`) operate on the repo
containing the current directory, resolved to its Git top-level or to the
directory itself outside Git. Global commands (`status`/`ls`, `doctor`, `ui`,
`skills global`, and the global section of `skills list`) run from any
directory.

| Command | Scope | Purpose |
|---|---|---|
| `halo init` | Repo | Register the repo with canonical context (default: Claude + Codex). |
| `halo claude` | Repo | Mount and launch `claude`. |
| `halo codex` | Repo | Mount and launch `codex`. |
| `halo run` | Repo | Mount and launch any CLI agent or command inside the mounted repo. |
| `halo mount` / `halo umount` (`unmount`) | Repo | Start or stop a detached shared FUSE mount. |
| `halo store` | Repo | Manage store order and conflict policy. |
| `halo edit` | Repo | Open the repo's context store directory in `$EDITOR`. |
| `halo status` (`ls`) | Global | Show mount state, enabled agents, and store paths for all repos. |
| `halo doctor` | Global | Check FUSE, executables, all repos, and skill references. |
| `halo skills` | Global / Repo | Choose which skills Claude and Codex see per repo. |
| `halo ui` | Global | Launch the native Halo desktop application. |

## `halo init`

```sh
halo init                         # defaults to all (Claude + Codex)
halo init --agent claude
halo init --agent codex
```

`--agent` accepts `claude`, `codex`, or `all`. Existing managed paths are moved
into the store after an all-or-nothing validation check; a lone `CLAUDE.md` is
normalized to `store/AGENTS.md`, and a single canonical `AGENTS.md` starter is
created when no guidance file exists yet. Existing registry entries without an
`agents` field remain Claude-only; legacy `"kimi"` entries are ignored (falling
back to `claude` and `codex` if `"kimi"` was the sole entry).

Halo refuses a collision between repo and store, a managed repo symlink, or an
agent-set change while the repo is mounted.

## `halo claude`, `halo codex`, and `halo run`

All three commands mount the union view and forward arguments after `--`
verbatim (use `--` so `halo` does not parse flags meant for the child process;
`kimi` below is an example third-party CLI):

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

`--lite` and `--fuse-only` are mutually exclusive. Without either flag, halo
attempts FUSE and falls back to `--lite` mode. The child's exit status is
propagated in both modes:

- In **FUSE mode**, the child runs in the union mount (`~/.halo/mnt/<id>/`),
  and the mount is torn down on normal return and `SIGINT`/`SIGTERM`.
- In **`--lite` mode**, the child runs in the real repo with temporary
  symlinks cleaned on normal return; `--lite` does not trap `SIGINT`/`SIGTERM`
  and reconciles leftovers on the next `--lite` run (see
  [Store & Lite Mode](../how-it-works/store-and-lite-mode.md)).

- **`halo claude` and `halo codex`** verify that the agent is enabled for the
  repo (returning an actionable `halo init --agent ...` error otherwise) and
  apply [`halo skills`](./skills.md) visibility filtering.
- **`halo run`** launches any executable inside the repo's union view (exposing
  whatever agents are enabled for the repo) without checking enabled agents and
  without applying `halo skills` filtering.

## `halo mount` / `halo umount`

`halo mount` starts a detached FUSE server exposing every enabled agent's
context. It requires a FUSE engine (it never falls back to `--lite`), waits for
a readiness signal before reporting success, is idempotent if already mounted,
and writes detached-server logs to `~/.halo/log/<id>.log`.

`halo umount` (alias `halo unmount`) tears down the mount and is a no-op if not
mounted.

## `halo store`

Run inside a registered repository. Unmount before changing settings.
The desktop **Settings** tab offers the same controls and can open each
source directory. Each action validates the proposed configuration before
saving it. The previous configuration survives a conflict.

| Command | Effect |
|---|---|
| `halo store list` | Print the policy and numbered reading order, starting at 1 |
| `halo store policy block` | Reject all file collisions (default) |
| `halo store policy append` | Allow collisions between Markdown files only |
| `halo store add PATH` | Append an existing directory that can also serve other repositories |
| `halo store reorder 2 3 1` | Supply every current position exactly once |
| `halo store remove 2` | Detach the second store without deleting files |

The original repository store can move in the order but remains attached.
It is still the target of `halo edit` and the desktop AGENTS.md editor.
If your shared store includes AGENTS.md, select Append before adding it
to a repo that already has the starter AGENTS.md.

## `halo edit`

Opens the current repo's store directory in `$EDITOR`, falling back to `vi`.

## `halo status`

Lists every registered repo with `idle`/`mounted` state, enabled agents, and
store path. Alias: `halo ls`.

## `halo doctor`

Reports:

- FUSE availability;
- whether `claude` and `codex` are on `PATH`;
- enabled agents, store health, and mount state per registered repo;
- skills named by any agent's global set or rules that are not installed.

## `halo skills`

See [Skills](./skills.md). Subcommands:

- `halo skills global add [--agent claude|codex] <names...>`
- `halo skills global remove [--agent claude|codex] <names...>`
- `halo skills list` (works outside a registered repo, skipping per-repo
  selection)

## `halo ui`

Launches the native Halo desktop application (built on `mygo`). From the
desktop window you can:

- browse, search, and add repositories;
- view repo status, edit `AGENTS.md` inline, browse store files, inspect
  per-repo skill selection, and mount or unmount detached FUSE views;
- toggle global skills for Claude and Codex;
- run `halo doctor` diagnostics and switch between System, Light, and Dark
  themes.

On Linux, `halo ui` requires GTK 4.14+ (`libgtk-4.so.1`); see
[Installation](../getting-started/installation.md#requirements).
