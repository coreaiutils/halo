---
title: Skills
description: Show Codex only the skills that fit each repo.
---

`halo codex` can show only the global skills selected by your rules and
always-visible list.
Halo reads global skills in place and keeps its own configuration under
[`HALO_HOME`](./config-and-paths.md).

| Setting | Codex |
|---|---|
| Skills read from | `~/.agents/skills/`, `~/.codex/skills/` |
| Global set | `~/.halo/skills-global-codex.json` |
| Project rules | `~/.halo/skills-rules-codex.json` |

## How a session is narrowed

For Codex, Halo passes one `-c skills.config=[...]` with `enabled=true` for
shown skills and `enabled=false` for hidden ones. Codex adds these to your own
`[[skills.config]]` entries, and Halo's win on the same path, so a skill you
disabled globally still shows in a repo whose rules select it.

Direct Codex launches retain the user's own settings.

## Rules

Without `skills-rules-codex.json` Halo leaves global skills unchanged.

```json
{
  "hide": "off",
  "rules": [
    { "match": "go.mod", "skills": ["golang"] },
    { "match": "docker-compose*.yml", "contains": "postgres", "skills": ["postgres"] },
    { "match": "db/**/*.sql", "skills": ["postgres"] }
  ]
}
```

The optional `hide` field accepts only `"off"`, the default.

Rule matching:

- a `match` without `/` checks every file's basename, at any depth;
- a `match` with `/` matches repo-relative path segments, with `**` matching
  zero or more whole segments;
- in a Git work tree, only tracked and untracked-but-not-ignored files are
  considered, so build output and dependencies are never scanned; outside Git,
  Halo walks the tree skipping `.git`, `node_modules`, and `vendor`;
- optional `contains` requires the matched file's first 1 MiB to contain the
  given substring;
- `skills` lists the skill names selected when the rule fires.

A skill's name is the `name:` in its `SKILL.md` frontmatter, or its directory
name when there is none. Dot-prefixed directories are skipped during discovery,
and when the same skill name appears in more than one global directory, the
first directory wins (for Codex, `~/.agents/skills/` shadows
`~/.codex/skills/`). With a rules file, Halo disables the other copies, because
Codex would otherwise load all of them.

## Global sets

Skills that should stay visible in every repo:

```sh
halo skills global add de-slop skill-creator
halo skills global add --agent codex review
halo skills global remove de-slop
```

`--agent` defaults to `codex`. Adding a skill the agent doesn't have installed
is an error. The change applies at the agent's next Halo launch. Global skills
can also be toggled in the native desktop app (`halo ui`).

## List

`halo skills list` prints, per agent, how many skills are installed, the
global set, and, inside a registered repo, which rules fired, which skills they
selected, and how many skills the session will hide. Names that aren't
installed are marked `[not installed]`.

`halo doctor` reports the same missing names, plus invalid rules.
