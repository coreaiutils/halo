---
title: Skills
description: A shared skill library with separate Claude and Codex selections.
---

# Skills

Halo keeps skill content in one library while maintaining independent global
and project selections for Claude Code and Codex.

## Model

| Layer | Claude | Codex |
|---|---|---|
| Shared content | `~/.halo/skills-library/` | same library |
| Global projection | `~/.claude/skills/` | `~/.agents/skills/` |
| Global set file | `skills-global.json` | `skills-global-codex.json` |
| Project projection | `<store>/.claude/skills/` | `<store>/.agents/skills/` |
| Project rules | `skills-rules.json` | `skills-rules-codex.json` |

Every projection is a symlink into the shared library. Reconciliation removes
only links halo can verify belong to that library; real files and foreign
symlinks are left untouched.

## Migrate

Move an agent's current global skill directories into the shared library:

```sh
halo skills migrate --dry-run                    # Claude default
halo skills migrate --agent claude --yes
halo skills migrate --agent codex --yes
```

The source is the agent's real global directory and does not follow
`HALO_HOME`. All names are preflighted before any move. A collision with content
already in the shared library aborts the entire migration; partial rename
failures roll back earlier moves.

Migration intentionally leaves that agent's global set empty. Add back only the
skills that should load everywhere.

## Global sets

```sh
halo skills global add --agent claude golang
halo skills global add --agent codex review
halo skills global remove --agent codex review
```

`--agent` defaults to `claude`. A successful change writes only that agent's
global-set JSON and immediately reconciles its native global skills directory.
The skill must already exist in the shared library.

## Project selection

Claude and Codex use separate rule files with the same schema:

```json
{
  "rules": [
    { "match": "go.mod", "skills": ["golang"] },
    { "match": "docker-compose*.yml", "contains": "postgres", "skills": ["postgres"] },
    { "match": "db/**/*.sql", "skills": ["postgres"] }
  ]
}
```

Each launcher evaluates only its own rules immediately before starting:

- `halo claude` reconciles `<store>/.claude/skills`;
- `halo codex` reconciles `<store>/.agents/skills`.

With no rules and no previously materialized project target, injection is a
strict no-op: halo does not create an empty managed directory. If rules are
later cleared or deleted, the next matching launcher still reconciles the
existing target and removes stale halo links.

Rule matching behavior:

- a `match` without `/` checks every basename recursively;
- a path pattern matches repo-relative segments, with `**` matching zero or
  more complete segments;
- `.git`, `node_modules`, and `vendor` are skipped;
- optional `contains` requires the matched file's first 1 MiB to contain the
  given substring;
- `skills` lists library names selected when the rule fires.

## List

`halo skills list` prints the shared library, both agents' global sets, and,
inside a registered repo, project selections for its enabled agents. Missing
library references are marked inline.

## Remove and undo

```sh
halo skills remove postgres
halo skills remove postgres --force
halo skills undo
```

Removal checks both global sets. Without `--force`, membership in either set is
an error naming the affected agent. With `--force`, halo unlinks the skill from
both global sets before moving its library directory into `.trash`. References
remaining in either rules file produce warnings and are also reported by
`halo doctor`.

`halo skills undo` reverses exactly the most recent migrate, global add, global
remove, or remove. The record stores agent provenance; removal records remember
membership in both global sets so undo can restore both projections. Legacy
undo records without an agent retain their original Claude meaning.
