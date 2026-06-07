# Quick Start

Once [installed](./installation.md), working with a repo is three steps.

```sh
cd ~/dev/labs/foo

halo init            # register the repo; move any existing CLAUDE.md/.claude
                     # into the store so the repo tree is clean
halo edit            # write your repo-specific context in $EDITOR
halo claude          # mount the union and launch Claude inside it
```

When `halo claude` exits, the mount is torn down automatically and your repo
directory is untouched.

## What each step does

### `halo init`

Registers the current repo (resolved to its git top-level, or the working
directory if it is not a git repo). If a `CLAUDE.md` or `.claude/` already exists
in the repo, it is **moved into the store** so the working tree is left clean. It
also seeds `<repo>/.git/info/exclude` so `git status` stays clean even if the
agent runs git inside the mount.

If a managed file exists in *both* the repo and the store, `init` refuses rather
than clobber either copy — resolve it manually and re-run.

### `halo edit`

Opens the store (where `CLAUDE.md` and `.claude/` live) in `$EDITOR` (falling
back to `vi`). This is how you author the context the agent will see — the files
never touch your repo.

### `halo claude`

Mounts the union of your repo and its store at `~/.halo/mnt/<id>`, then launches
`claude` with its working directory set to the mount. The agent sees `CLAUDE.md`
and `.claude/` as if they were in the repo. Arguments after `halo claude` are
passed through to `claude` verbatim. On exit (or `SIGINT`/`SIGTERM`), the mount
is unmounted.

No FUSE engine? Use `halo claude --lite` — see
[The Store & Lite Mode](../how-it-works/store-and-lite-mode.md).

## Checking state

```sh
halo status          # list managed repos and whether each is mounted
halo doctor          # check FUSE engine, claude, and per-repo health
```

## Leaving a mount running

`halo claude` mounts only for the life of the session. To keep a mount up
independently (e.g. to point another tool at it):

```sh
halo mount           # mount detached, return immediately
halo umount          # tear it down
```
