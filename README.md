# halo

Halo keeps project instructions and skills outside the repository. On macOS
and Linux, `halo codex` starts Codex in the original checkout. Your editor,
Git, file watchers and Codex see the same code changes immediately, including
renames and atomic saves.

## Canonical context

```text
~/.halo/store/<repo-id>/       edit the canonical context with halo edit
    AGENTS.md
    AGENTS.override.md         optional
    .agents/skills/...
~/.halo/native/<repo-id>/      private snapshots for Codex sessions
~/dev/labs/foo/                original working directory for code changes
```

Halo supplies instructions and skills through the Codex App Server.
A command like `cat AGENTS.md` in the project root cannot read the stored
instructions by that path. Use `halo edit` to access the store.

## Install

With [Homebrew](https://brew.sh) (macOS and Linux):

```sh
brew install --cask coreaiutils/tap/halo
```

Or build from source (requires Go 1.27.3+ and `~/.local/bin` on `PATH`):

```sh
git clone https://github.com/coreaiutils/halo.git
cd halo
go build -o ~/.local/bin/halo ./cmd/halo
```

Install Codex CLI and run `halo doctor` to check the required App Server
features. On Linux, `halo ui` requires GTK 4.14+ (`libgtk-4.so.1`). See
[Installation](docs/getting-started/installation.md) for full requirements and
`mise` contributor tasks.

## Use

```sh
cd ~/dev/labs/foo
halo init              # register repo with canonical AGENTS.md
halo edit              # open the repo's store directory in $EDITOR
halo codex             # work in the original checkout
halo ui                # open the desktop app
```

Forward flags with `halo codex -- exec "Review the diff"`. Use
`halo codex --resume ID` to return to a previous snapshot. Halo prints
the ID at launch. Start a fresh session to pick up store changes.

Use `halo status` (`halo ls`) to list registrations and `halo skills` to
manage skill visibility.
See [CLI Commands](docs/reference/cli-commands.md) for the full command and
flag reference, and [Quick Start](docs/getting-started/quick-start.md) for
onboarding details.

## Share context across repositories

After `halo init`, use **Settings** in `halo ui` or run these commands in the repository.
Choose existing directories containing only the context to expose.

```sh
halo store policy append
halo store add ~/context/team
halo store add ~/context/personal
halo store list
halo store reorder 2 3 1
```

This reads team, personal and repository Markdown in that order. The default
`block` policy rejects duplicate files. `append` combines only matching
`.md` paths. Both policies merge directories recursively.

Halo creates a private snapshot from the ordered sources for each new
conversation. See [Stores and sessions](docs/how-it-works/native-context.md).

## Desktop UI (`halo ui`)

Use `halo ui` to manage repositories, edit `AGENTS.md`, inspect stores,
toggle skills and run diagnostics.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/halo-ui-dark.png">
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/halo-ui-light.png">
  <img alt="Halo desktop UI showing registered repositories, context stores and canonical guidance" src="docs/assets/halo-ui-light.png">
</picture>

## State and scope

Halo stores registrations, context, snapshots and skill rules under `~/.halo`.
Set `HALO_HOME` to choose another location outside the project. Nested
`AGENTS.md` files and `.codex/` configuration remain in the repository.

Codex needs the experimental `selectedCapabilityRoots` field and
`thread/inject_items`. Halo stops if the CLI is incompatible. It checks
for root context collisions at startup and normal exit. Shell commands
can still create real files at those paths. See
[Session safety](docs/internals/routing-and-safety.md) for details.

## Documentation

The full documentation lives in the [Blume](https://useblume.dev) site,
published at **<https://coreaiutils.github.io/halo/>** (source under
[`docs/`](docs/)):

- [Installation](docs/getting-started/installation.md) & [Quick Start](docs/getting-started/quick-start.md)
- [Stores and sessions](docs/how-it-works/native-context.md)
- [CLI Commands](docs/reference/cli-commands.md), [Configuration & Paths](docs/reference/config-and-paths.md), & [Skills](docs/reference/skills.md)
- [Session safety](docs/internals/routing-and-safety.md)

Build and preview locally with `mise run docs` / `mise run docs:serve`.

## License

Halo is licensed under the [GNU Affero General Public License v3.0](LICENSE).
