# halo

Keep AI-agent context files (`AGENTS.md`, `AGENTS.override.md`, `.agents/`, and
projected `CLAUDE.md` / `.claude/`) **out of your repository entirely** while
Claude Code, Codex, and any `AGENTS.md`-compatible CLI still see them during
development. No clutter in `ls`, the IDE file tree, fuzzy finders, `grep`, or
`git status`, even mid-session.

## The idea: one canonical store, projected per agent

The files cannot be both "invisible to me" and "visible to the agent" in the same
directory. So halo keeps a **single canonical source of truth** (`AGENTS.md` and
`.agents/`) in the store and projects Claude's paths automatically in the FUSE
union:

```
~/.halo/store/<repo-id>/      Canonical AI context (single source of truth)
    AGENTS.md
    AGENTS.override.md        (optional)
    .agents/skills/...
    .claude/...               (optional: Claude-only settings/commands)
        │  unioned via in-process FUSE with
        ▼
~/dev/labs/foo/               your real repo (pristine, never touched)
        │  presented at
        ▼
~/.halo/mnt/<repo-id>/        what `halo claude` / `halo codex` / `halo run` runs inside
    src/ ...        → real repo (read/write passthrough)
    AGENTS.md       → store/AGENTS.md
    .agents/        → store/.agents/
    CLAUDE.md       → virtual projection of store/AGENTS.md (unless store/CLAUDE.md exists)
    .claude/skills/ → virtual projection of store/.agents/skills/
```

You, your editor, and `git` use the **real repo** and never see the AI files.
Claude Code, Codex, and any other CLI agent run against the **mount**, where
canonical files exist natively and Claude's paths are projected transparently.

### Write routing (no copy-back daemon)

The union routes writes by which branch owns the parent directory:

| Agent action | Lands in |
|---|---|
| edit `src/main.go` | real repo (parent `src/` is there) |
| edit `AGENTS.md` | store (`store/AGENTS.md`) |
| edit `CLAUDE.md` (projected) | store (`store/AGENTS.md`) |
| create `.agents/skills/x/SKILL.md` | store (`store/.agents/skills/x/SKILL.md`) |
| create `.claude/skills/x/SKILL.md` (projected) | store (`store/.agents/skills/x/SKILL.md`) |
| create `.claude/settings.json` | store (`store/.claude/settings.json`, materializes `.claude/`) |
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
halo init              # register repo with canonical AGENTS.md (enables claude + codex)
halo edit              # write your repo-specific context in $EDITOR
halo claude            # mount the union and launch Claude (sees CLAUDE.md -> AGENTS.md)
halo codex             # or launch Codex in the same union view
halo run -- kimi       # or launch any other AGENTS.md-compatible CLI
```

When the launched agent exits, the mount is torn down automatically. Your repo
directory was never modified.

If a repo already has a lone `CLAUDE.md` when you run `halo init`, halo moves
and normalizes it to `store/AGENTS.md` automatically (Claude continues to see it
as `CLAUDE.md` via projection). If both `CLAUDE.md` and `AGENTS.md` exist in the
repo, both are moved into the store and the physical `store/CLAUDE.md` takes
precedence over the projection so nothing is lost.

### Commands

| Command | Purpose |
|---|---|
| `halo init [--agent claude\|codex\|all]` | register repo (default: `all`), move existing managed files into canonical store, seed `.git/info/exclude` |
| `halo claude [args]` | mount + launch claude in the mount (auto-falls back to `--lite` if FUSE is unavailable or the mount fails) |
| `halo claude --lite` | force the no-FUSE fallback |
| `halo claude --fuse-only` | require the FUSE mount; abort instead of falling back to `--lite` |
| `halo codex [args]` | mount + launch codex with the same engine flags and fallback behavior |
| `halo run <cmd> [args]` | mount + launch any CLI agent or command inside the mounted repo |
| `halo mount` / `halo umount` | leave a mount running / tear it down |
| `halo edit` | open the store in `$EDITOR` |
| `halo status` | list managed repos, enabled agents, and mount state |
| `halo doctor` | check FUSE, agent executables, per-repo health, skill references |
| `halo skills ...` | show Claude and Codex only the skills that fit each repo ([docs](docs/reference/skills.md)) |

## `--lite` mode (no FUSE)

For locked-down machines or CI: halo symlinks the store's managed entries and
top-level projections (`CLAUDE.md` → `store/AGENTS.md`) into the repo for the
session and removes them on exit (leftovers from a crash are cleaned on the next
run). **Weaker guarantee**: the files are visible in the repo *while the session
runs*, and nested projections (`.claude/skills`) require FUSE. halo prints a
warning when this mode is active.

`halo claude`, `halo codex`, and `halo run` enter this mode automatically when
no FUSE engine is present or the mount fails to come up (a wedged mount is
bounded by a short timeout rather than hanging). To keep the strong invisibility
guarantee and never silently degrade, pass `--fuse-only`.

## Codex scope

Halo manages root `AGENTS.md`, root `AGENTS.override.md`, and `.agents/`.
Nested `AGENTS.md` files remain normal repository files because their
directory-scoped placement is meaningful. Project `.codex/` configuration,
hooks, and rules also remain in the repository and are never moved by halo.
These paths follow Codex's official
[instruction discovery](https://learn.chatgpt.com/docs/agent-configuration/agents-md)
and [filesystem skills](https://learn.chatgpt.com/docs/build-skills)
conventions.

## State

Everything lives under `~/.halo` (override with `HALO_HOME`):

```
~/.halo/registry.json              repo/store/mount/enabled-agent index
~/.halo/store/<id>/                per-repo canonical context
~/.halo/mnt/<id>/                  mountpoint
~/.halo/log/<id>.log               detached-mount logs
~/.halo/skills-global.json         Claude always-visible skills
~/.halo/skills-rules.json          Claude project selection rules
~/.halo/skills-global-codex.json   Codex always-visible skills
~/.halo/skills-rules-codex.json    Codex project selection rules
~/.halo/skills-settings/<id>.json  generated `claude --settings` file
```

Skill content stays where the agent (or your installer) put it, outside
`HALO_HOME`: `~/.claude/skills` for Claude, `~/.agents/skills` and
`~/.codex/skills` for Codex. halo only reads those directories.
