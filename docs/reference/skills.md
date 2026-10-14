---
title: Skills
description: Show Claude Code and Codex only the skills that fit each repo.
---

Every skill installed globally is advertised to every session, whatever the
repo is. `halo skills` narrows that per repo: when `halo claude` or
`halo codex` launches, the skills selected for the repo stay visible and the
rest are hidden through the agent's own visibility settings.

halo never moves, copies, or links skill content. Skills stay where the agent
or your installer put them, and halo only reads those directories:

| | Claude Code | Codex |
|---|---|---|
| Skills read from | `~/.claude/skills/` | `~/.agents/skills/`, `~/.codex/skills/` |
| Global set | `skills-global.json` | `skills-global-codex.json` |
| Project rules | `skills-rules.json` | `skills-rules-codex.json` |
| Applied with | `claude --settings` (`skillOverrides`) | `codex -c skills.config=[...]` |

Kimi is not supported.

## How a session is narrowed

At launch, each skill the agent would load globally is either shown or hidden:

- **shown**: it's in the agent's global set, or a rule for this repo selects it;
- **hidden**: everything else.

For Claude, halo writes `~/.halo/skills-settings/<id>.json` with a
`skillOverrides` entry per skill (`"on"` for shown, the hide mode for hidden)
and passes it with `--settings`. Claude merges these keys with your user and
project `skillOverrides`, and halo's values win on the keys it sets.

For Codex, halo passes one `-c skills.config=[...]` with `enabled=true` for
shown skills and `enabled=false` for hidden ones. Codex adds these to your own
`[[skills.config]]` entries, and halo's win on the same path, so a skill you
disabled globally still shows in a repo whose rules select it.

Nothing is written into the repo or the store. Launching `claude` or `codex`
directly, without halo, shows every skill as before.

If you pass your own `--settings` to `halo claude`, halo leaves the session
alone and prints a warning rather than guess how to combine the two files.

## Rules

Each agent has its own rules file. Without one, halo doesn't touch that
agent's skills at all.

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

`hide` sets what happens to a hidden skill:

- `"off"` (default): removed from the session entirely;
- `"name-only"`: Claude keeps only the skill's name in its listing, which costs
  less context than the full description but still lets Claude find it by
  name. Codex has no equivalent; `name-only` in `skills-rules-codex.json` is an
  error.

Rule matching:

- a `match` without `/` checks every file's basename, at any depth;
- a `match` with `/` matches repo-relative path segments, with `**` matching
  zero or more whole segments;
- in a git work tree, only tracked and untracked-but-not-ignored files are
  considered, so build output and dependencies are never scanned; outside git,
  halo walks the tree skipping `.git`, `node_modules`, and `vendor`;
- optional `contains` requires the matched file's first 1 MiB to contain the
  given substring;
- `skills` lists the skill names selected when the rule fires.

A skill's name is the `name:` in its `SKILL.md` frontmatter, or its directory
name when there is none.

## Global sets

Skills that should stay visible in every repo:

```sh
halo skills global add de-slop skill-creator
halo skills global add --agent codex review
halo skills global remove de-slop
```

`--agent` defaults to `claude`. Adding a skill the agent doesn't have installed
is an error. The change applies at the agent's next halo launch.

## List

`halo skills list` prints, per agent, how many skills are installed, the
global set, and, inside a registered repo, which rules fired, which skills they
selected, and how many skills the session will hide. Names that aren't
installed are marked `[not installed]`.

`halo doctor` reports the same missing names, plus a Codex rules file that sets
`name-only`.
