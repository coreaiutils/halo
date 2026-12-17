---
title: Session Safety
description: Initialization, snapshot validation and the limits of root collision checks.
---

## Initialization

`internal/store` checks all managed root paths for collisions and symlinks
before moving any files. `halo init` moves them with `os.Rename`. If a later
move fails, Halo attempts to roll back earlier moves. Moving across filesystems
can fail with `EXDEV`. Initialization leaves Git exclusion rules untouched.

`internal/registry` serializes updates using a file lock. It writes a unique
temporary file, syncs it and renames it into place. Reading an older entry
ignores obsolete fields. A subsequent save writes the current format.

## Snapshot integrity

`internal/overlay` validates source paths, file types and conflicts in store
order. `internal/native` creates a fresh private snapshot for each conversation.
Its files are owner-readable. An executable skill asset retains owner execute
permission. Project code stays in the original checkout.

The launcher checks the Codex App Server schema before starting a new thread.
It uses the experimental `selectedCapabilityRoots` field and supplies project
instructions as a user message through `thread/inject_items`. The message stays
in Codex history. After the server releases its writer, the launcher runs
`codex resume` or `codex exec resume` with the thread UUID.

On resume Halo checks the UUID, original repository, client and snapshot
directory. A digest covers relative paths, file permissions and file contents.
If validation fails the session stops. Resuming requires the original
snapshot even if the store has since changed.

## Root collisions

A shell command can write directly to the checkout, including `AGENTS.md`,
`AGENTS.override.md` and `.agents/`. Halo checks these names before launch and
after normal child exit, including dangling links. It leaves conflicting
files untouched. A conflict produces a failure status if the child succeeded.
A failing child keeps its exit code.

This check cannot prevent a write or detect a file removed before exit. Git
ignore rules, including local exclusions from earlier versions, can hide such
files from `git status`. Use `halo doctor` to check registered roots.
Review the contents before resolving a conflict. Use `halo edit` to update
the store and start a new session to load the edited instructions.

## Access and retention

The active Codex permission profile governs tool access. Snapshot validation
detects accidental changes. It does not isolate processes sharing the same
user account. Snapshots remain under `HALO_HOME` until removed. Deleting a
snapshot prevents Halo from resuming the session and leaves Codex history intact.
