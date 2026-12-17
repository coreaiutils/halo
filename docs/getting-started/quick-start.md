---
title: Quick Start
description: Register a repo and launch Codex through halo.
---

After [installing halo](./installation.md), initialize a repository and launch
your agent:

```sh
cd ~/dev/labs/foo

halo init              # register the repo
halo edit              # open its store in $EDITOR
halo codex             # start Codex in this repository
```

## What initialization manages

`halo init` checks all managed paths for collisions and symlinks before
moving root-level `AGENTS.md`, `AGENTS.override.md` and `.agents/` into the
store. It creates a starter `AGENTS.md` if needed. Existing Git exclusions
are left unchanged.

Nested `AGENTS.md` files keep their original scope. Project `.codex/`
configuration, hooks, rules and other files stay in place. See
[Configuration & Paths](../reference/config-and-paths.md).

## Starting and resuming a session

`halo codex` loads [external instructions and skills](../how-it-works/native-context.md)
and runs in the original checkout. To edit the context, use `halo edit`
and start a new conversation. To reuse a previous snapshot, supply the ID
printed at launch.

```sh
halo codex -- exec "Review the diff"
halo codex --resume "$ID"
```

## Checking state and desktop UI

```sh
halo status          # registered repositories and stores
halo doctor          # Codex capabilities, repositories and skills
halo ui              # open the desktop app
```

Use the desktop app to register repositories, edit instructions, configure
[skills](../reference/skills.md) and inspect stores.

See [CLI Commands](../reference/cli-commands.md) for the complete command and
flag reference.
