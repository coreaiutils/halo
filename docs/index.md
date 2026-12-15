---
title: Introduction
description: halo keeps AI-agent context files out of your repo while agents still see them.
---

`halo` keeps AI-agent context files (`AGENTS.md`, `AGENTS.override.md`,
`.agents/`, and projected `CLAUDE.md` / `.claude/`) **out of your repository
entirely**, while Claude Code, Codex, and any `AGENTS.md`-compatible CLI still
see them during development. In the default FUSE (Filesystem in Userspace)
mode, they never appear in `ls`, the IDE file tree, fuzzy finders, `grep`, or
`git status`, not even mid-session.

Status: Linux (`fuse3`/`fuse`) and macOS (`macFUSE`) are supported for the
default mount mode; `--lite` mode needs no FUSE engine, `halo ui` requires GTK
4.14+ on Linux, and Windows is out of scope. See
[Installation](./getting-started/installation.md).

## The problem

A file can't be both "invisible to me" and "visible to the agent" in the same
directory. The usual workarounds (gitignoring the files, stuffing them in a
side folder, symlinking them in) all leave clutter somewhere: in the working
tree, in `git status`, or in your editor.

## The idea: two views, one project

Halo gives you two paths over the same project:

```text
~/.halo/store/<repo-id>/      Canonical AI context (single source of truth)
    AGENTS.md
    AGENTS.override.md        (optional)
    .agents/skills/...
    .claude/...               (optional: Claude-only settings/commands)
        │  unioned via in-process FUSE with
        ▼
~/dev/labs/foo/               your real repo (no AI context files)
        │  presented at
        ▼
~/.halo/mnt/<repo-id>/        what `halo claude` / `halo codex` / `halo run` runs inside
    src/ ...        → real repo (read/write passthrough)
    AGENTS.md       → store/AGENTS.md
    .agents/        → store/.agents/
    CLAUDE.md       → projected from store/AGENTS.md (unless store/CLAUDE.md exists)
    .claude/skills/ → projected from store/.agents/skills/
```

You, your editor, and Git use the **real repo** and never see the AI files.
The selected agent runs against the **mount**, where the enabled agents'
context transparently exists. When the session ends, the mount is torn down
and no AI context files exist in your repo directory.

## How it fits together

- The **store** holds the AI files, outside the repo, under `~/.halo`.
- A **FUSE union mount** merges the real repo with the store, presenting both at
  a mountpoint. Reads prefer the store; writes are routed back to whichever
  branch owns the path, so no copy-back daemon is needed.
- A **registry** maps each repo's real path to its store and mountpoint.
- A **`--lite` fallback** uses temporary symlinks instead of FUSE for
  locked-down machines, at the cost of a weaker (files-visible-during-session)
  guarantee.
- **Per-repo skill filtering** ([`halo skills`](./reference/skills.md)) controls
  which installed Claude and Codex skills are visible in each repository.
- A **native desktop app** ([`halo ui`](./reference/cli-commands.md#halo-ui))
  manages repositories, edits `AGENTS.md`, browses stores, toggles global
  skills, and runs diagnostics.

Start with the [Quick Start](./getting-started/quick-start.md), or read
[The Union Mount](./how-it-works/union-mount.md) to understand the model.
