# Skills

Claude Code loads every skill under `~/.claude/skills` into every session,
regardless of what the repo actually is. `halo skills` lets a personal skill
collection grow without every session paying for all of it: skills live in a
halo-managed library, and only a curated subset is ever exposed to Claude
Code at a time.

## The model

- **Library** (`~/.halo/skills-library/`) — the source of truth for every
  migrated skill's content. Nothing reads from here directly; skills are only
  ever exposed via a symlink into one of the two tiers below.
- **Global tier** (`~/.claude/skills/`) — a small, explicitly curated set of
  skills symlinked from the library, present in every session regardless of
  project. Managed with `halo skills global add`/`remove`.
- **Project tier** (`<store>/.claude/skills/`, per repo) — computed from
  `skills-rules.json` and re-materialized on every `halo claude`. It rides
  along with the existing union mount / `--lite` symlink, so it's visible
  only inside the session, never written into the real repo.

Both tiers are plain symlinks into the library; halo only ever adds or
removes a symlink it created itself (verified by resolving where it points),
so a real file or a symlink halo didn't create is never touched.

## `halo skills migrate`

One-time, explicit move of everything currently in `~/.claude/skills` into
the library. This empties the global tier — that's expected, not a mistake:
`migrate` only relocates content, it makes no judgment about what should stay
global. The command prints a reminder to run `halo skills global add` next.

```sh
halo skills migrate --dry-run   # preview, nothing moves
halo skills migrate             # prompts for confirmation
halo skills migrate --yes       # skip the prompt
```

Every name is checked against the library before anything moves, so a
collision on any one name aborts the whole migration rather than leaving it
half done. If a rename itself fails partway through (e.g. an I/O error),
already-moved names are rolled back.

## `halo skills global add` / `halo skills global remove`

```sh
halo skills global add doc-coauthoring de-slop skill-creator
halo skills global remove de-slop
```

Updates `skills-global.json` and immediately re-symlinks `~/.claude/skills`
to match, so the change is visible in the next Claude Code session. Adding a
name that isn't in the library is an error.

## `halo skills list`

Prints three sections: the full library, the current global set, and — if
run inside a repo already registered with `halo init` — what the rules file
currently selects for that repo.

## `halo skills remove`

Deletes skills from the library entirely — distinct from `skills global
remove`, which only stops symlinking a skill into `~/.claude/skills` while
leaving its content in the library.

```sh
halo skills remove de-slop
halo skills remove de-slop --force   # also drop it from the global set first
```

Refuses to remove a skill that's still in the global set unless `--force` is
passed; with `--force`, it's unlinked from the global set (and
`~/.claude/skills` re-reconciled) before its content is trashed, so no
symlink is left dangling. If a `skills-rules.json` rule still names a removed
skill, the command prints a warning — it edits neither the rules file nor any
repo's project-tier selection, since the next `halo claude` for a repo whose
rules still reference the name would otherwise silently fail to select it.
[`halo doctor`](./cli-commands.md#halo-doctor) also flags this ongoing
mismatch if you don't catch the warning at removal time.

Content isn't deleted outright — it moves into a hidden `.trash` directory
inside the library, so `halo skills undo` (below) can bring it back.

## `halo skills undo`

Reverses the single most recent `migrate`, `global add`, `global remove`, or
`remove`. There's no multi-step history: every mutating command overwrites
the undo record on success, so `undo` only ever goes back one step, and
running it twice in a row does nothing the second time ("nothing to undo").

```sh
halo skills undo
```

This matters because `halo skills migrate` always operates on the real
`~/.claude/skills` — that path is intentionally independent of `HALO_HOME`,
so pointing `HALO_HOME` at a scratch directory to test safely does **not**
sandbox `migrate`. `undo` is the safety net for that case: nothing `halo
skills` does is a one-way door.

## `skills-rules.json`

Lives at `~/.halo/skills-rules.json` (respects `HALO_HOME`). If this file has
never existed and `halo claude` has never selected anything for a repo, the
project tier is a strict no-op — nothing is created under the store, so
repos that don't use skills at all are unaffected. Deleting the file (or
clearing its rules) after prior use correctly cleans up: the previously
selected project-tier skills are removed on the next `halo claude`, same as
selecting none.

```json
{
  "rules": [
    { "match": "go.mod", "skills": ["alex-golang-guidelines", "modern-go-guidelines", "failsafe-go"] },
    { "match": "docker-compose*.yml", "contains": "postgres", "skills": ["postgres"] },
    { "match": "*.sql", "skills": ["postgres", "mysql"] }
  ]
}
```

Each rule:

- `match` — a glob. A pattern with no `/` is checked against the **basename**
  of every file in the repo tree, at any depth (`.git`, `node_modules`, and
  `vendor` are skipped). A pattern containing `/` is matched segment by
  segment against the path relative to the repo root; a segment that is
  exactly `**` matches zero or more whole path segments, so `**/*.sql` fires
  at any depth and `db/**/*.sql` fires anywhere under `db/`.
- `contains` (optional) — if set, the rule only fires when a matched file's
  content holds this substring (read up to 1MB). This is how a
  Postgres-in-docker-compose signal works without parsing YAML.
- `skills` — the skill names to select when the rule fires.

Selection is recomputed on every `halo claude` invocation and is a cheap,
read-only walk of the repo, so there's nothing to keep in sync by hand.
