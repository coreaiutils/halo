---
title: Introduction
description: Keep Codex project instructions and skills outside the checkout.
---

Halo lets Codex edit files directly in the same checkout as your editor,
Git and file watchers. It keeps project context in a separate directory
and delivers it through the Codex App Server on macOS and Linux.

```sh
halo init
halo edit
halo codex
```

## What goes where

- The repository contains your code, nested instructions and project configuration.
- The [store](./how-it-works/native-context.md) holds root instructions and skills.
- A private snapshot records the context for each Codex conversation.
  Resume with `halo codex --resume ID` to reuse that snapshot. Start a new
  conversation to pick up changes.

Use [`halo ui`](./reference/cli-commands.md#halo-ui) to manage repositories,
edit instructions, browse stores and configure [skills](./reference/skills.md).

Start with [Installation](./getting-started/installation.md) and
[Quick Start](./getting-started/quick-start.md).
