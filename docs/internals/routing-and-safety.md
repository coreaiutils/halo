---
title: Routing, Resolution & Safety
description: The union filesystem's routing rules and safety guarantees.
---

This page documents the rules the union filesystem follows, and the guarantees
that keep your repo and store from being corrupted. It is the reference for
anyone modifying the mount.

## Resolution (reads)

For an **existing** path, halo checks the store branch first, then the repo:

```
store/<rel>        exists? → use it
projected(rel)     active? → use store/<target> (e.g. CLAUDE.md → AGENTS.md)
repo/<rel>         exists? → use it
otherwise                  → ENOENT
```

Store-first means the AI files always win, and everything else falls through to
the real repo. `readdir` merges both branches with the same precedence.

## Routing (new entries)

A **new** entry is created in the branch that owns its **visible parent
directory**:

- At the **root**, an enabled agent's managed name goes to the **store**:
  `AGENTS.md`/`AGENTS.override.md`/`.agents` (canonical) plus
  `CLAUDE.md`/`.claude` when Claude is enabled. Any other new top-level entry
  goes to the **repo** (the shared root prefers the repo).
- Below the root, halo resolves the parent and creates in whichever branch
  actually owns it. Because resolution is store-first, a store directory that
  *shadows* a same-named repo directory (e.g. a store `.claude` over a repo
  `.claude`) keeps its new children in the **store**; they never leak into the
  hidden repo directory.

This routing is applied uniformly to create, mkdir, and symlink, and to the
destination of a rename.

## Safety guarantees

halo deliberately refuses operations that would silently corrupt the separation
between repo and store.

### Cross-branch renames are refused

A rename whose destination would land in a different branch than its source is
rejected with `EXDEV`. This prevents, for example, renaming a repo file over the
store-backed `CLAUDE.md` and writing a hidden repo copy while the visible store
file is left untouched. The destination branch is chosen from the *visible*
destination, not merely from the parent.

### Unsupported rename flags are rejected

`RENAME_EXCHANGE` and `RENAME_NOREPLACE` cannot be honored across two branches,
so any nonzero rename flag returns `EINVAL` rather than silently falling back to
a plain rename.

### No whiteouts (by design)

halo implements no overlay-style whiteout layer. It assumes managed names live
**only** in the store, an invariant `halo init` enforces by refusing to move a
managed file that exists in both the repo and the store. In normal use there is
therefore no shadowed repo copy for a delete to reveal.

### Setattr fidelity

Beyond size and mode, `setattr` applies timestamp (`atime`/`mtime`) and ownership
(`uid`/`gid`) changes through to the backing file, symlink-safely, so tools that
rely on `touch`, `cp -p`, tar, or `chown` behave correctly through the mount. A
partial set (only mtime, say) leaves the unset attribute untouched.

### Readdir surfaces real errors

A directory listing skips a branch only when it legitimately lacks the directory
(`ENOENT`); a permission or I/O error is surfaced rather than returned as a
partial-but-successful listing.

## `init` (MoveIn) is all-or-nothing

Moving existing AI files into the store is two-pass: every managed name is
validated first (none may clobber an existing store entry, none may be a
symlink), and only then are they moved. If a later move fails, the already-moved
names are rolled back, so a failed `halo init` never leaves the repo partially
stripped.

## Lite-mode cleanup

In [`--lite` mode](../how-it-works/store-and-lite-mode.md), cleanup removes a repo
entry only when **all** of these hold:

1. it is a symlink (never a real file),
2. its target, after canonicalizing the symlink components of the target's
   parent directory, resolves **inside** the store.

Resolving the parent (rather than dereferencing the final element) catches a
symlinked intermediate directory that escapes the store, while still cleaning up
a genuine halo link even when the store entry it points at is itself a symlink,
or when the store file has since been deleted (a dangling link). The net effect:
halo never deletes a file it did not create.

## Mount readiness

A detached `halo mount` launches a hidden `__serve` child and learns the outcome
over a readiness pipe (the child signals `ok` once the mount is up, or an error).
The parent reports success only on a real signal (with a kernel
`Mounted()` check as an authoritative tiebreaker), so a slow or failed mount is
never misreported.

## Platform

halo builds and runs on **Linux and macOS**. It uses POSIX FUSE and syscall APIs
directly; the few platform differences (the `stat` mode-bits width and the
`UTIME_OMIT` sentinel that leaves a timestamp untouched) are isolated in small
build-tagged shims (`utimeomit_{linux,darwin}.go`). The default mount mode needs
a FUSE engine (`fuse3`/`fuse` on Linux, macFUSE on macOS); `--lite` mode needs
neither. Windows is out of scope.
