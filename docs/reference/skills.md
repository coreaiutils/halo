---
title: Skills
description: A shared skill library with separate Claude, Codex, and Kimi selections.
---

# Skills

Halo keeps skill content in one library while maintaining independent global
and project selections for Claude Code, Codex, and Kimi. Codex paths follow the
official [filesystem skills convention](https://learn.chatgpt.com/docs/build-skills);
Kimi paths follow the [Agent Skills](https://moonshotai.github.io/kimi-cli/en/customization/skills.html)
convention.

## Model

| Layer | Claude | Codex | Kimi |
|---|---|---|---|
| Shared content | `~/.halo/skills-library/` | same library | same library |
| Global projection | `~/.claude/skills/` | `~/.agents/skills/` | `~/.kimi/skills/` |
| Global set file | `skills-global.json` | `skills-global-codex.json` | `skills-global-kimi.json` |
| Project projection | `<store>/.claude/skills/` | `<store>/.agents/skills/` | `<store>/.kimi/skills/` |
| Project rules | `skills-rules.json` | `skills-rules-codex.json` | `skills-rules-kimi.json` |

Every projection is a symlink into the shared library. Reconciliation removes
only links halo can verify belong to that library; real files and foreign
symlinks are left untouched.

## Migrate

Move an agent's current global skill directories into the shared library:

```sh
halo skills migrate --dry-run                    # Claude default
halo skills migrate --agent claude --yes
halo skills migrate --agent codex --yes
halo skills migrate --agent kimi --yes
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
halo skills global add --agent kimi review
halo skills global remove --agent codex review
```

`--agent` defaults to `claude`. A successful change writes only that agent's
global-set JSON and immediately reconciles its native global skills directory.
The skill must already exist in the shared library.

## Project selection

Claude, Codex, and Kimi use separate rule files with the same schema:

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
- `halo codex` reconciles `<store>/.agents/skills`;
- `halo kimi` reconciles `<store>/.kimi/skills`.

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

`halo skills list` prints the shared library, every agent's global set, and,
inside a registered repo, project selections for its enabled agents. Missing
library references are marked inline.

## Remove

```sh
halo skills remove postgres
halo skills remove postgres --force
```

Removal checks every global set. Without `--force`, membership in any set is
an error naming the affected agent. With `--force`, halo unlinks the skill from
all global sets before moving its library directory into `.trash`. References
remaining in any rules file produce warnings and are also reported by
`halo doctor`.

## Undo

Every mutating verb has its own `undo` child, scoped to reversing only that
verb's own most recent invocation:

```sh
halo skills migrate undo
halo skills global add undo
halo skills global remove undo
halo skills remove undo
```

There is a single shared undo record, not one per verb: it holds whatever
mutating action ran most recently, regardless of which verb produced it.
Each scoped `undo` checks that record's type before acting — `halo skills
migrate undo` only proceeds if the last recorded action really was a
migrate. If a different action ran more recently (e.g. a `global add` right
after a `migrate`), it refuses and names the correct command instead of
silently undoing the wrong thing:

```
halo: error: the most recent undoable action was "global-add", not "migrate"; run `halo skills global add undo` instead
```

Undo is single-step only: there's no multi-level history, and once reversed
the record is cleared, so running the same `undo` again reports "nothing to
undo." The record stores agent provenance; removal records remember
membership across all global sets so `remove undo` can restore every
projection. Legacy undo records without an agent retain their original
Claude meaning.
