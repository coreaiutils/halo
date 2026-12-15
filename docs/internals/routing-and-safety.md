---
title: Routing, Resolution & Safety
description: The union filesystem's routing rules and safety guarantees.
---

This page documents Halo's package architecture, the formal rules the union
filesystem follows, the safety guarantees that protect your repo and store, and
known operational limitations. It is the reference for anyone modifying the
mount or orchestration layers. For the conceptual overview, see
[The Union Mount](../how-it-works/union-mount.md).

## System architecture and layer boundaries

Halo is a pure-Go binary with no CGO requirement:

- **`cmd/halo`**: CLI entrypoints (`init`, `claude`, `codex`, `run`, `mount`,
  `umount`, `__serve`, `edit`, `status`, `doctor`, `skills`, `ui`). `cmd/halo/ui.go`
  wires `halo ui` directly to `internal/desktop`.
- **`internal/desktop`**: Native desktop application built on
  `github.com/egoist/mygo` (dynamically loaded via `purego` without CGO).
  `service.go` implements a UI-agnostic backend (`desktop.Service`) wrapping
  `registry`, `store`, `mount`, `agents`, and `skills` with no `mygo` imports;
  `ui.go` and `views_*.go` hold reactive `mygo` signals and views that call
  `Service` asynchronously. Both live in package `internal/desktop`, and
  `service.go` mirrors CLI orchestration (`init`, detached `mount` readiness
  handshake, `doctor`, `skills`), so behavioral changes in `cmd/halo` must stay
  aligned with `internal/desktop/service.go`.
- **`internal/mount`**: In-process FUSE union filesystem (`go-fuse`) and
  mount/unmount lifecycle.
- **`internal/fallback`**: No-FUSE `--lite` temporary symlink runner and safe
  containment-checked cleanup.
- **`internal/store` & `internal/registry`**: Per-repo store initialization
  (`MoveIn`, `Scaffold`, `SeedExclude`) and file-locked `registry.json`
  persistence.
- **`internal/agents` & `internal/skills`**: Agent definitions (managed paths,
  projections, global skill directories) and per-repo skill discovery, rule
  matching, and visibility flag generation.

## Resolution (reads)

For an **existing** path, Halo checks the physical store branch first, then
active virtual projections into the store, then the repo:

```text
store/<rel>        exists? → use it
projected(rel)     active? → use store/<target> (e.g. CLAUDE.md → AGENTS.md)
repo/<rel>         exists? → use it
isVirtualDir(rel)  true?   → synthesize intermediate dir (e.g. .claude)
otherwise                  → ENOENT
```

A projection is active only when its virtual path does not physically exist in
the store and its canonical target does. When a nested projection such as
`.claude/skills` is active and `store/.claude` does not physically exist,
`Lookup` and `Getattr` synthesize `.claude` as a virtual intermediate directory
by borrowing ownership and timestamps from the store root.

For `readdir`, if the directory itself is a projected path (such as
`.claude/skills`), Halo lists `store/<target>` directly. Otherwise, `readdir`
merges the store and repo branches (store winning on name collisions) and
appends synthetic child entries (`virtualChildren`) for active projections and
virtual intermediate directories.

## Routing (new entries)

A **new** entry is routed through `resolveCreate`:

- **Projected paths**: if the new path falls under an active projection (for
  example, creating `.claude/skills/foo/SKILL.md`), Halo translates it to the
  canonical store target (`store/.agents/skills/foo/SKILL.md`).
- **Root entries**: an enabled agent's managed name goes to the **store**
  (`AGENTS.md`, `AGENTS.override.md`, `.agents`, plus `CLAUDE.md` and `.claude`
  when Claude is enabled). Any other new top-level entry goes to the **repo**
  (the shared root prefers the repo).
- **Below the root**: Halo resolves the visible parent and creates in whichever
  branch owns it. Because resolution is store-first, a store directory that
  *shadows* a same-named repo directory (for example, a store `.claude` over a
  repo `.claude`) keeps its new children in the **store**; they never leak into
  the hidden repo directory.
- **Lazy parent materialization**: when `Create`, `Mkdir`, `Symlink`, or
  `Rename` targets a new sibling under a virtual intermediate directory (for
  example, creating `.claude/settings.json` when only `.claude/skills` is
  projected), Halo materializes the backing parent directory (`store/.claude`)
  via `os.MkdirAll` before performing the operation.

This routing is applied uniformly to `Create`, `Mkdir`, `Symlink`, and the
destination of `Rename`.

## Safety guarantees

Halo deliberately refuses operations that would silently corrupt the separation
between repo and store or destroy canonical files through a virtual alias.

### Virtual projection protection

- **`Unlink` on a projection root returns `EPERM`**: deleting an exact virtual
  projection root (such as `CLAUDE.md` projected from `AGENTS.md`) is refused
  with `EPERM` so the canonical store target is never removed accidentally.
- **`Rmdir` on a projection root or virtual dir**: removing an exact virtual
  projection root (such as `.claude/skills`) returns `EPERM`; removing a virtual
  intermediate directory (such as `.claude`) returns `ENOTEMPTY`.
- **`Rename` of a projection root or virtual dir returns `EPERM`**: renaming
  from an exact virtual projection root or a virtual intermediate directory is
  refused with `EPERM`.
- **`Rename` onto a projected path (`renameDst`)**: maps the destination to
  `store/<target>` and requires the source to live in the store branch,
  returning `EXDEV` if the source is in the repo branch.
- **`Setattr` on a virtual intermediate dir**: acts as a no-op returning
  synthesized store-root directory metadata rather than `ENOENT`.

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

Halo implements no overlay-style whiteout layer. It assumes managed names live
**only** in the store, an invariant `halo init` enforces by refusing to move a
managed file that exists in both the repo and the store. In normal use there is
therefore no shadowed repo copy for a delete to reveal.

### Setattr fidelity

Beyond size and mode, `setattr` applies timestamp (`atime`/`mtime`) and ownership
(`uid`/`gid`) changes through to the backing file, symlink-safely, so tools that
rely on `touch`, `cp -p`, `tar`, or `chown` behave correctly through the mount.
A partial set (only `mtime`, say) leaves the unset attribute untouched.

### Readdir surfaces real errors

A directory listing skips a branch only when it lacks the directory (`ENOENT`);
a permission or I/O error is surfaced rather than returned as a
partial-but-successful listing.

## Atomic initialization

Moving existing AI files into the store (`store.MoveIn`) is two-pass: every
managed name is validated first in a preflight pass (none may clobber an
existing store entry, none may be a symlink), and only then are they moved. If a
later move fails, the already-moved names are rolled back on a best-effort
basis, so a failed `halo init` never leaves the repo partially stripped.

## Lite-mode cleanup

In [`--lite` mode](../how-it-works/store-and-lite-mode.md), cleanup removes a
repo entry only when **all** of these hold:

1. it is a symlink (never a real file),
2. its target, after canonicalizing the symlink components of the target's
   parent directory, resolves **inside** the store.

Resolving the parent (rather than dereferencing the final element) catches a
symlinked intermediate directory that escapes the store, while still cleaning up
a genuine Halo link even when the store entry it points at is itself a symlink,
or when the store file has since been deleted (a dangling link). The net effect:
Halo never deletes a file it did not create.

## Mount readiness and timeouts

- **Short kernel cache TTLs:** `mount.Mount` sets both `EntryTimeout` and
  `AttrTimeout` to `1s` so out-of-band edits made directly in the real repo are
  reflected promptly through the mount.
- **Mount startup timeout (`10s`):** `mount.Mount` bounds `fs.Mount` with a
  `10s` timeout (`mountTimeout`). If the FUSE engine wedges (for example, an
  unapproved macFUSE kext on macOS), Halo returns a timeout error and spawns a
  reaper goroutine to unmount any late-arriving server so it cannot leak behind
  the caller's back.
- **Detached readiness handshake (`30s` backstop):** a detached `halo mount`
  (and `desktop.Service.MountRepo`) launches a hidden `halo __serve <id>` child
  with a readiness pipe on fd 3 and waits up to `30s` for `ok` or `err:<msg>`.
  The parent reports success only on a real signal, with a kernel `Mounted()`
  check as an authoritative tiebreaker so a slow or failed mount is never
  misreported.

## Platform

Halo builds and runs on **Linux and macOS**. It uses POSIX FUSE and syscall APIs
directly, isolating small OS differences (such as `stat` mode-bit width and the
`UTIME_OMIT` sentinel) in build-tagged shims. The default mount mode needs a
FUSE engine (`fuse3`/`fuse` on Linux, macFUSE on macOS); `--lite` mode needs no
FUSE engine. The optional native desktop UI (`halo ui`) uses AppKit on macOS and
dynamically loads **GTK 4.14+** (`libgtk-4.so.1`) via `purego` on Linux;
CLI-only usage does not require GTK4.

## Known limitations

- **Concurrent `--lite` sessions on the same repo:** `fallback.Run` has no
  session lock or refcount. Running two `--lite` sessions against the same repo
  concurrently causes the second session's startup reconciliation or whichever
  session exits first to remove symlinks out from under the other. In addition,
  `--lite` does not trap `SIGINT`/`SIGTERM` for teardown (relying on next-run
  reconciliation), and `halo umount` does not remove `--lite` symlinks.
- **Nested projections in `--lite` mode:** `--lite` skips `.claude/skills` →
  `.agents/skills` with a warning, so repo-local skills in
  `store/.agents/skills/` are invisible to Claude Code in `--lite` mode unless
  physically present in `store/.claude/skills/`.
- **Same-filesystem `halo init`:** `store.MoveIn` moves existing repo files into
  the store with `os.Rename`. If `HALO_HOME` and the target repository reside on
  different filesystems or mountpoints, `halo init` fails with `EXDEV`.
- **Git worktrees and submodules:** `store.SeedExclude` checks whether
  `<repo>/.git` is a directory and silently skips worktrees and submodules where
  `.git` is a file, so managed names are not automatically added to
  `info/exclude` there.
- **Windows unsupported:** Halo depends on POSIX FUSE and syscall APIs; Windows
  is out of scope.
