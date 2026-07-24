# halo

Keep AI-agent context files (`CLAUDE.md`, `.claude/`, root `AGENTS.md`,
`.agents/`, and `.kimi/`) **out of your repository entirely** while Claude
Code, Codex, and Kimi still see them during development. No clutter in `ls`,
the IDE file tree, fuzzy finders, `grep`, or `git status`, even mid-session.

## The idea: two views, one project

The files cannot be both "invisible to me" and "visible to the agent" in the same
directory. So halo gives you two paths over the same project:

```
~/.halo/store/<repo-id>/      AI context lives here (the source of truth)
    CLAUDE.md
    .claude/...
    AGENTS.md
    AGENTS.override.md
    .agents/...
    .kimi/...
        │  unioned via in-process FUSE with
        ▼
~/dev/labs/foo/               your real repo (pristine, never touched)
        │  presented at
        ▼
~/.halo/mnt/<repo-id>/        what `halo claude` / `halo codex` / `halo kimi` runs inside
    src/ ...      → real repo (read/write passthrough)
    CLAUDE.md     → store
    .claude/      → store
    AGENTS.md      → store
    AGENTS.override.md → store
    .agents/       → store
    .kimi/         → store
```

You, your editor, and `git` use the **real repo** and never see the AI files.
Claude Code, Codex, and Kimi run against the **mount**, where the enabled
context files transparently exist.

### Write routing (no copy-back daemon)

The union routes writes by which branch owns the parent directory:

| Agent action | Lands in |
|---|---|
| edit `src/main.go` | real repo (parent `src/` is there) |
| edit `CLAUDE.md` | store (lives only there) |
| create `.claude/commands/x.md` | store (parent `.claude/` is there) |
| edit `AGENTS.md` | store (lives only there) |
| create `.agents/skills/x/SKILL.md` | store (parent `.agents/` is there) |
| create `.kimi/skills/x/SKILL.md` | store (parent `.kimi/` is there) |
| create a new top-level file | real repo (root resolves repo-first) |

A one-time entry in `<repo>/.git/info/exclude` keeps `git status` clean even if
the agent runs git inside the mount.

## Install

With [Homebrew](https://brew.sh) (macOS and Linux):

```sh
brew install alexrios/tap/halo
```

Or build from source:

```sh
go build -o ~/.local/bin/halo ./cmd/halo
```

Requires a FUSE engine: `fuse3` on Linux, macFUSE on macOS. Without one, use
`--lite` (see below).

## Developing halo

Not an install method for users — [mise](https://mise.jdx.dev) is only for
working on halo itself. It pins the Go toolchain and wraps the dev tasks:

```sh
mise install        # install the pinned Go version
mise run install    # build + install to ~/.local/bin/halo
mise tasks          # list all tasks (build, test, vet, fmt, check, ...)
```

## Documentation

The full documentation lives in the [Blume](https://useblume.dev) site,
published at **<https://alexrios.github.io/halo/>** (source under
[`docs/`](docs/)):
getting started, how the union mount works, the CLI reference, and the routing &
safety internals. Build and read it locally:

```sh
mise run docs        # build to docs/dist/
mise run docs:serve  # live-reload preview at http://localhost:4321/halo
```

## Use

```sh
cd ~/dev/labs/foo
halo init --agent all  # register; move all agents' root context into the store
halo edit              # write your repo-specific context in $EDITOR
halo claude            # mount the union and launch Claude
halo codex             # or launch Codex in the same union view
halo kimi              # or launch Kimi in the same union view
```

When the launched agent exits, the mount is torn down automatically. Your repo
directory was never modified.

`halo init` still defaults to `--agent claude` for backward compatibility.
Run `halo init --agent codex` or `halo init --agent kimi` later to add another
agent to an existing registration.

### Commands

| Command | Purpose |
|---|---|
| `halo init [--agent claude\|codex\|kimi\|all]` | register repo, enable agent context, move existing managed files, seed `.git/info/exclude` |
| `halo claude [args]` | mount + launch claude in the mount (auto-falls back to `--lite` if FUSE is unavailable or the mount fails) |
| `halo claude --lite` | force the no-FUSE fallback |
| `halo claude --fuse-only` | require the FUSE mount; abort instead of falling back to `--lite` |
| `halo codex [args]` | mount + launch codex with the same engine flags and fallback behavior |
| `halo kimi [args]` | mount + launch kimi with the same engine flags and fallback behavior |
| `halo mount` / `halo umount` | leave a mount running / tear it down |
| `halo edit` | open the store in `$EDITOR` |
| `halo status` | list managed repos, enabled agents, and mount state |
| `halo doctor` | check FUSE, all agent executables, per-repo health, skills-library integrity |
| `halo skills ...` | manage a shared skills library and project a curated subset into each repo ([docs](docs/reference/skills.md)) |

## `--lite` mode (no FUSE)

For locked-down machines or CI: halo symlinks all enabled agents' store files
into the repo for the session and removes them on exit (leftovers from a crash
are cleaned on the next run). **Weaker guarantee**: the files are visible in
the repo *while the session runs*. halo prints a warning when this mode is active.

`halo claude`, `halo codex`, and `halo kimi` enter this mode automatically when
no FUSE engine is present or the mount fails to come up (a wedged mount is
bounded by a short timeout rather than hanging). To keep the strong invisibility
guarantee and never silently degrade, pass `--fuse-only`.

## Codex scope

Halo manages Codex's root `AGENTS.md`, root `AGENTS.override.md`, and
`.agents/` directory. Nested `AGENTS.md` files remain normal repository files
because their directory-scoped placement is meaningful. Project `.codex/`
configuration, hooks, and rules also remain in the repository and are never
moved by halo. These paths follow Codex's official
[instruction discovery](https://learn.chatgpt.com/docs/agent-configuration/agents-md)
and [filesystem skills](https://learn.chatgpt.com/docs/build-skills)
conventions.

## Kimi scope

Halo manages Kimi's root `AGENTS.md` and `.kimi/` directory. Nested
`AGENTS.md` files remain normal repository files because their directory-scoped
placement is meaningful. These paths follow Kimi's official
[getting started](https://moonshotai.github.io/kimi-cli/en/guides/getting-started.html)
and [Agent Skills](https://moonshotai.github.io/kimi-cli/en/customization/skills.html)
conventions.

## State

Everything lives under `~/.halo` (override with `HALO_HOME`):

```
~/.halo/registry.json              repo/store/mount/enabled-agent index
~/.halo/store/<id>/                per-repo agent context
~/.halo/mnt/<id>/                  mountpoint
~/.halo/log/<id>.log               detached-mount logs
~/.halo/skills-library/            shared skill content
~/.halo/skills-global.json         Claude global skill set
~/.halo/skills-rules.json          Claude project selection rules
~/.halo/skills-global-codex.json   Codex global skill set
~/.halo/skills-rules-codex.json    Codex project selection rules
~/.halo/skills-global-kimi.json    Kimi global skill set
~/.halo/skills-rules-kimi.json     Kimi project selection rules
```

The projected global skill directories remain agent-owned and therefore live
outside `HALO_HOME`: `~/.claude/skills` for Claude, `~/.agents/skills` for
Codex, and `~/.kimi/skills` for Kimi.
