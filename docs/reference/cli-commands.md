---
title: CLI Commands
description: Every halo command, in full.
---

Repo-scoped commands (`init`, `codex`,
`edit`, `store`, and the per-repo section of `skills list`) operate on the repo
containing the current directory, resolved to its Git top-level or to the
directory itself outside Git. Global commands (`status`/`ls`, `doctor`, `ui`,
`skills global`, and the global section of `skills list`) run from any
directory.

| Command | Scope | Purpose |
|---|---|---|
| `halo init` | Repo | Register the repo with canonical context. |
| `halo codex` | Repo | Launch Codex with canonical context. |
| `halo store` | Repo | Manage store order and conflict policy. |
| `halo edit` | Repo | Open the repo's context store directory in `$EDITOR`. |
| `halo status` (`ls`) | Global | Show registrations and store paths. |
| `halo doctor` | Global | Check Codex capabilities, repositories and skill references. |
| `halo skills` | Global / Repo | Choose which skills Codex sees per repo. |
| `halo ui` | Global | Launch the native Halo desktop application. |
| `halo --version` | Global | Print the version. |

## `halo init`

```sh
halo init
halo init --agent codex
```

`--agent` defaults to `codex` and accepts `all` for compatibility. Halo
checks the entire set for collisions and symlinks before moving `AGENTS.md`,
`AGENTS.override.md` and `.agents/` from the root to the store. If needed,
it creates a starter `AGENTS.md`. Other files stay in place.

## `halo codex`

Start a native session in a registered repository on macOS or Linux.

```sh
halo codex
halo codex -- exec "Summarize this project"
halo codex --resume "$ID"
halo codex --resume "$ID" -- exec "Review the diff"
```

Halo prints the session ID to stderr. Pass that UUID to `--resume` to
continue with the same snapshot. Put Codex flags after `--` and repeat
any client restrictions each time. An unknown ID, a changed snapshot or
an incompatible client stops the launch.

* Halo combines one or more stores using the configured conflict policy and
  snapshots project instructions and skills under `~/.halo/native/<repo-id>/codex/`.
  It retains these private files for resume without automatic expiry. Start
  a fresh conversation after changing the store. Global skill rules are
  evaluated at launch. Hooks, settings and commands in the store stay out
  of the snapshot.
* Codex requires an App Server with experimental `selectedCapabilityRoots` and `thread/inject_items`.
  Halo adds the first nonempty `AGENTS.override.md` or `AGENTS.md` as a user
  message in a new thread. The instructions remain in client history. The
  foreground command uses `codex resume` or `codex exec resume`, so its flags
  must be valid for that subcommand. The client's permission profile stays
  in effect.

The agent edits the real checkout. Use `halo edit` for store changes. Halo
checks for managed names in the root before launch and after normal child
exit. A conflict is reported with a nonzero status and all files are left
in place. A failing child keeps its exit code. These checks cannot prevent
a command from creating a file during the session or detect one already
removed. Git exclusions may hide it from `git status`.

## `halo store`

Run inside a registered repository. Store changes apply to new sessions.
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
The value can include arguments, as in `EDITOR="code --wait"`. In that case the
shell parses it, so quote an editor path that contains spaces.

## `halo status`

Lists registered repositories, enabled agents and ordered store paths.
The alias is `halo ls`.

## `halo doctor`

Checks the installed Codex App Server schema for external skill roots and
instruction injection without starting a thread. It also reports the Codex
executable, invalid stores, missing skills and reserved root names that would
block a native session. The exit status is nonzero if any check finds a problem.

## `halo skills`

See [Skills](./skills.md). Subcommands:

- `halo skills global add [--agent codex] <names...>`
- `halo skills global remove [--agent codex] <names...>`
- `halo skills list` (works outside a registered repo, skipping per-repo
  selection)

## `halo ui`

Launches the desktop app. Register repositories, edit `AGENTS.md`, browse
context stores, order sources, toggle global skills and review diagnostics.
The desktop checks for the executable on `PATH`. Use the CLI doctor for the
full schema check.

On Linux, `halo ui` requires GTK 4.14+ (`libgtk-4.so.1`); see
[Installation](../getting-started/installation.md#requirements).
