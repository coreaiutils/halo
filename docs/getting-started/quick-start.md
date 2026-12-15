---
title: Quick Start
description: Register a repo and launch Claude Code or Codex through halo.
---

Enable one agent or both:

```sh
cd ~/dev/labs/foo

halo init              # register repo with canonical AGENTS.md (enables claude + codex)
halo edit              # edit the store in $EDITOR
halo claude            # launch Claude in the union view (CLAUDE.md projected from AGENTS.md)
halo codex             # or launch Codex in the same view
halo run -- kimi       # or launch any other AGENTS.md-compatible CLI
```

`halo init` defaults to `--agent all` (Claude + Codex) and creates a single
canonical `AGENTS.md` starter. If your repo already has a lone `CLAUDE.md`,
`halo init` moves and normalizes it to `store/AGENTS.md` automatically so there
is only one file to maintain.

When the launched agent exits, the mount is torn down automatically and the
real repo remains untouched.

## What initialization manages

| Agent | Managed root paths | Projections |
|---|---|---|
| Claude | `AGENTS.md`, `AGENTS.override.md`, `.agents/`, `CLAUDE.md`, `.claude/` | `CLAUDE.md` → `AGENTS.md`, `.claude/skills` → `.agents/skills` |
| Codex | `AGENTS.md`, `AGENTS.override.md`, `.agents/` | — (native canonical) |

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

## Launch behavior

`halo claude`, `halo codex`, and `halo run` set the child process working
directory to the union mount and pass trailing arguments through verbatim:

```sh
halo claude -- --resume
halo codex -- --full-auto
halo run -- kimi --agent okabe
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
