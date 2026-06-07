# The Store & Lite Mode

## The store

Each managed repo has a **store**: a directory under `~/.halo` that physically
holds the AI context (`CLAUDE.md` and `.claude/`) so it never lives in the repo.
The store is the source of truth; the [union mount](./union-mount.md) presents it
alongside the real repo.

```
~/.halo/store/<repo-id>/
    CLAUDE.md
    .claude/...
```

The set of names halo manages is fixed: `CLAUDE.md` and `.claude`. Everything
else resolves to the real repo.

### How files get into the store

- **`halo init`** moves any existing `CLAUDE.md`/`.claude` out of the repo and
  into the store (refusing to clobber, and refusing to pull in a symlink that
  would expose an external target). If the store has no managed files yet, it
  seeds a starter `CLAUDE.md`.
- **`halo edit`** opens the store in `$EDITOR` so you can author the context
  directly.

The repo id is a stable slug derived from the repo's canonical path: a readable
basename plus a short hash, so two repos that share a basename never collide.

## `--lite` mode (no FUSE)

For locked-down machines or CI where FUSE is unavailable, `halo claude --lite`
skips the union mount entirely. Instead it **symlinks** the store's managed files
into the repo for the duration of the session, then removes them on exit.
Leftover links from a crashed run are cleaned up on the next invocation.

```sh
halo claude --lite
```

halo also falls back to `--lite` automatically when no FUSE engine is present,
printing a notice when it does.

### The weaker guarantee

Unlike the FUSE union, lite mode makes the AI files **visible in the repo while
the session runs** — they show up in `ls`, your editor, and `grep` until the
session ends. halo prints a warning whenever lite mode is active so this is never
a surprise.

Cleanup is careful: halo only removes a repo entry if it is a symlink that
resolves into the store, so it never deletes a real file you placed there. See
[Routing, Resolution & Safety](../internals/routing-and-safety.md#lite-mode-cleanup)
for the exact rule.

## Choosing a mode

| | FUSE union (default) | `--lite` |
|---|---|---|
| AI files visible in repo | never | during the session |
| Requires a FUSE engine | yes | no |
| Mechanism | in-process union mount | symlinks added/removed per session |
| Best for | normal development | locked-down hosts, CI |
