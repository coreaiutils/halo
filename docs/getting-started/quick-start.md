---
title: Quick Start
description: Register a repo and launch Claude Code or Codex through halo.
---

# Quick Start

Enable one agent or both:

```sh
cd ~/dev/labs/foo

halo init --agent all  # move every agent's root context into the store
halo edit              # edit the store in $EDITOR
halo claude            # launch Claude in the union view
halo codex             # or launch Codex in the same view
halo kimi              # or launch Kimi in the same view
```

`halo init` defaults to `--agent claude` for compatibility. To add another agent
to an existing registration, run `halo init --agent codex` or
`halo init --agent kimi`; halo preserves the already-enabled context and records
all selected agents.

When the launched agent exits, the mount is torn down automatically and the
real repo remains untouched.

## What initialization manages

| Agent | Managed root paths | Starter |
|---|---|---|
| Claude | `CLAUDE.md`, `.claude/` | `CLAUDE.md` |
| Codex | `AGENTS.md`, `AGENTS.override.md`, `.agents/` | `AGENTS.md` |
| Kimi | `AGENTS.md`, `.kimi/` | `AGENTS.md` |

Existing managed paths are moved into the store only after the entire selected
set passes collision and symlink preflight. The names are also added
idempotently to `<repo>/.git/info/exclude`.

Enabling another agent while a detached mount is active is refused; run
`halo umount`, repeat `halo init --agent ...`, then remount.

## Agent boundaries

Halo manages only root agent guidance plus each agent's own dot-directory.
Nested `AGENTS.md` files remain in the repo because their directory placement
controls their scope. Project `.codex/` configuration, hooks, and rules also
remain ordinary repo files and are never moved. See each agent's official
documentation for the underlying conventions:

- Claude Code: [CLAUDE.md](https://docs.anthropic.com/en/docs/claude-code/claude-md)
- Codex: [AGENTS.md](https://learn.chatgpt.com/docs/agent-configuration/agents-md)
- Kimi: [AGENTS.md](https://moonshotai.github.io/kimi-cli/en/guides/getting-started.html)

## Launch behavior

`halo claude`, `halo codex`, and `halo kimi` set the child process working
directory to the union mount and pass trailing arguments through verbatim:

```sh
halo claude -- --resume
halo codex -- --full-auto
halo kimi -- --agent okabe
```

All commands try FUSE first, automatically fall back to `--lite`, and accept
`--fuse-only` when a weaker fallback is unacceptable. In a repo with multiple
agents enabled, every enabled context set is visible in the shared session view;
each agent automatically loads its own native files.

## Checking state

```sh
halo status          # mounted state, enabled agents, and store path
halo doctor          # FUSE, agent executables, repos, and skills
```

To leave the shared union view running independently:

```sh
halo mount
halo umount
```
