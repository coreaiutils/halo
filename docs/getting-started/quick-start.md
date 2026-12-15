---
title: Quick Start
description: Register a repo and launch Claude Code or Codex through halo.
---

After [installing halo](./installation.md), initialize a repository and launch
your agent:

```sh
cd ~/dev/labs/foo

halo init              # register repo with canonical AGENTS.md (enables claude + codex)
halo edit              # open the repo's store directory in $EDITOR
halo claude            # launch Claude in the union view (CLAUDE.md projected from AGENTS.md)
halo codex             # or launch Codex in the same view
halo run -- kimi       # or launch any other AGENTS.md-compatible CLI
```

`halo init` defaults to `--agent all` (Claude + Codex) and creates a single
canonical `AGENTS.md` starter. If your repo already has a lone `CLAUDE.md`,
`halo init` moves and normalizes it to `store/AGENTS.md` automatically so there
is only one file to maintain (see
[Store & Lite Mode](../how-it-works/store-and-lite-mode.md) for all
normalization rules).

When the launched agent exits, the mount is torn down automatically and no AI
context files remain in the real repo.

## What initialization manages

Existing managed paths are moved into the store only after the entire selected
set passes an all-or-nothing collision and symlink validation check (see
[Routing, Resolution & Safety](../internals/routing-and-safety.md)). The
managed names are also added idempotently to `<repo>/.git/info/exclude`.

See [Configuration & Paths](../reference/config-and-paths.md) for the full
managed-paths and projections matrix.

Enabling another agent while a detached mount (`halo mount`) is active is
refused; run `halo umount`, repeat `halo init --agent ...`, then remount.

## Agent boundaries

Halo manages only root agent guidance (`AGENTS.md`, `AGENTS.override.md`,
`CLAUDE.md`), `.agents/`, and `.claude/`. Nested `AGENTS.md` files remain in
the repo because their directory placement controls their scope. Project
`.codex/` configuration, hooks, and rules also remain ordinary repo files and
are never moved. See each agent's official documentation for the underlying
conventions:

- Claude Code: [CLAUDE.md](https://docs.anthropic.com/en/docs/claude-code/claude-md)
- Codex: [AGENTS.md](https://learn.chatgpt.com/docs/agent-configuration/agents-md)

## Launch behavior

`halo claude`, `halo codex`, and `halo run` set the child process working
directory to the union mount and pass trailing arguments after `--` through
verbatim (for example, `kimi` below is an arbitrary third-party CLI):

```sh
halo claude -- --resume
halo codex -- --full-auto
halo run -- kimi --agent okabe
```

All three commands try FUSE first, automatically fall back to
[`--lite` mode](../how-it-works/store-and-lite-mode.md), and accept
`--fuse-only` when a weaker fallback is unacceptable. In a repo with multiple
agents enabled, every enabled context set is visible in the shared session view;
each agent loads its own native files.

`halo claude` and `halo codex` check that the agent is enabled for the repo and
apply [`halo skills`](../reference/skills.md) visibility filtering. `halo run`
executes any command in the mounted repo without an enabled-agent check or
`halo skills` filtering.

## Checking state and desktop UI

```sh
halo status          # mounted state, enabled agents, and store path
halo doctor          # FUSE, agent executables, repos, and skills
halo ui              # launch the native desktop app
```

`halo ui` lets you register repositories, edit `AGENTS.md`, browse stores,
toggle global skills, manage detached mounts, and run doctor checks visually.

To leave the shared union view running independently from the CLI:

```sh
halo mount
halo umount
```

See [CLI Commands](../reference/cli-commands.md) for the complete command and
flag reference.
