# CLI Commands

`halo`: invisible AI context for Claude Code. Every command operates on
the repo containing your current working directory (resolved to the git
top-level, or the working directory if it is not a git repo).

| Command | Aliases | Purpose |
|---|---|---|
| [`init`](#halo-init) | | Register the repo; move existing AI files into the store. |
| [`claude`](#halo-claude) | | Mount the union and launch `claude` inside it. |
| [`mount`](#halo-mount) | | Mount the union and leave it running (detached). |
| [`umount`](#halo-umount) | `unmount` | Tear down the current repo's mount. |
| [`edit`](#halo-edit) | | Open the store (`CLAUDE.md`/`.claude`) in `$EDITOR`. |
| [`status`](#halo-status) | `ls` | List managed repos and mount state. |
| [`doctor`](#halo-doctor) | | Check FUSE engine, `claude`, and per-repo health. |
| [`skills`](./skills.md) | | Manage the skills library, global set, and per-repo selection. |

---

## `halo init`

Registers the current repo and moves any existing `CLAUDE.md`/`.claude` into the
store so the repo tree stays clean. Seeds a starter `CLAUDE.md` if the store is
empty, and adds the managed names to `<repo>/.git/info/exclude`.

Refuses to proceed if a managed name exists in both the repo and the store, or if
a managed repo entry is a symlink. Nothing is moved unless all managed names pass
these checks first.

## `halo claude`

Mounts the union and launches `claude` with its working directory set to the
mount. Arguments after the command are passed through to `claude` verbatim. The
mount is torn down on exit and on `SIGINT`/`SIGTERM`.

```sh
halo claude                      # plain launch
halo claude --lite               # no-FUSE symlink fallback
halo claude -- --resume          # everything after `--` goes to claude
```

| Flag | Meaning |
|---|---|
| `--lite` | Skip FUSE; symlink the store files into the repo for the session (files visible while running). halo also falls back to this automatically when no FUSE engine is present. |

## `halo mount`

Mounts the union and leaves a **detached** server running (it survives the
shell). Use this to keep a mount up independently of a `claude` session. The
command waits for the mount to actually come up before reporting success and
points you at the log if it does not.

## `halo umount`

Tears down the current repo's mount. Alias: `unmount`. A no-op (with a message)
if the repo is not currently mounted.

## `halo edit`

Opens the store directory in `$EDITOR` (falling back to `vi`). This is where you
author `CLAUDE.md` and `.claude/`; they never touch the repo.

## `halo status`

Lists managed repos and, for each, whether it is currently mounted (`idle` vs
`mounted`) along with its store path. Alias: `ls`.

## `halo doctor`

Diagnostics:

- whether a usable FUSE engine is present (with install hints if not; `--lite`
  still works either way),
- whether `claude` is on your `PATH`,
- per registered repo: whether the store exists and whether it is mounted,
- the skills library: any global-set or `skills-rules.json` entry that names
  a skill missing from the library (see [Skills](./skills.md)).

## `halo skills`

Manages the halo-managed skills library. See [Skills](./skills.md) for the
full model and `skills-rules.json` format. Subcommands: `migrate`,
`global add`/`global remove`, `list`, `remove`, `undo`.
