---
title: Stores and Sessions
description: How Halo gives Codex external instructions and skills.
---

## The store

`halo init` moves canonical root entries into `~/.halo/store/<id>/`.
It creates a starter `AGENTS.md` when needed. Edit the store with
`halo edit` or use the desktop editor for `AGENTS.md`.

```text
AGENTS.md
AGENTS.override.md
.agents/skills/
```

Halo uses the first nonempty instruction file, checking
`AGENTS.override.md` before `AGENTS.md`. Only the two guidance files
and files under `.agents/skills/` enter the snapshot. Halo leaves nested
instructions and project `.codex/` configuration in the checkout.

## Multiple stores

Use dedicated, disjoint directories outside the repository.
[Store commands](../reference/cli-commands.md#halo-store) and the desktop
Settings tab let you order them and choose a conflict policy.

```sh
halo store policy append
halo store add ~/context/team
halo store reorder 2 1
```

This example puts team instructions before repository instructions.
Directories combine recursively. The default `block` policy rejects
duplicate files. The `append` policy combines Markdown files at the same
relative path in reading order, with one blank line between contributions.
File and directory collisions, links and special files are rejected.

## A conversation uses one snapshot

For each new conversation Halo copies the selected context into a private
snapshot under `~/.halo/native/<id>/codex/`. It starts a Codex thread in
the original checkout, supplies the snapshot as an external skill root and
adds project instructions to the thread history. A shell in that checkout
sees ordinary project files. Code changes are immediately visible to Git
and file watchers.

Halo prints the thread ID to stderr. Run `halo codex --resume ID` in the
same repository to continue. Resume validates the stored snapshot even
when an original store is offline. [Global skill rules](../reference/skills.md)
are evaluated at each launch.

Snapshots have no automatic expiry. Deleting one prevents Halo from
resuming its thread. See [Session safety](../internals/routing-and-safety.md).
