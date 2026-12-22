# Native Codex context

[`halo codex`](../../docs/how-it-works/native-context.md)
keeps Codex, the editor, Git and file watchers in the original checkout.
Halo snapshots only `AGENTS.md`, `AGENTS.override.md` and `.agents/skills/`.
The same native workflow applies on macOS and Linux.

## Reproduce

The integration tests require macOS or Linux, cgo, Git, Bash and Codex CLI. They build
the Halo executable, create disposable homes, repositories and stores,
and use a loopback provider with programmed tool responses. The real
Codex tool runner executes the actions. No model inference is required.
The fixtures set `features.omit_skill_descriptions=false`, because recent
Codex versions send only skill names by default.

The probes use FSEvents and kqueue on macOS and inotify on Linux.
On Linux, run `codex sandbox -- /bin/echo ok` from a writable checkout
to verify that Codex can start a sandboxed command independently of Halo.
If this fails with `bwrap: loopback: Failed RTM_NEWADDR`, check that
the distribution's `bubblewrap` package is installed and its AppArmor
profile covers the executable. See the [Codex sandbox setup](https://developers.openai.com/codex/concepts/sandboxing/).

```sh
mise exec -- go test -tags nativeprobe -race -count=1 -v ./experiments/native
```

## Delivery and resume

Halo combines the stores using the configured conflict policy. The
[Codex App Server](https://developers.openai.com/codex/app-server/)
starts a thread in the original checkout. The experimental
`selectedCapabilityRoots` field points to the snapshot for skill discovery.
The launcher checks the installed schema before creating a thread.
It injects the first nonempty `AGENTS.override.md` or `AGENTS.md` as a
user message with `thread/inject_items`. The message stays in client
history. After the App Server releases its writer, the foreground CLI
opens the thread with `codex resume` or `codex exec resume`.

A trial that refreshed the same directory mixed old guidance with new
skill metadata. Halo now keeps a private snapshot per thread and verifies
the repository, client, ID, paths, modes and file content before reuse.
Snapshots have no automatic expiry. Local checks detect accidental drift.
Removing the snapshot will break resume and leave Codex history intact.

## Checks on macOS 27.3 arm64 with Codex CLI 0.167.1

| Check | Observed |
|---|---|
| TestNativeCLI | Registered a Git checkout with `halo init`, configured two stores through `halo store`, checked instruction order and invoked a project skill. A resumed conversation kept its original snapshot and edited code. A fresh conversation received the updated instructions and skill description. Also covered rejected options, exit code 42 and conflicts. |
| TestInteractive | Moved root instructions and project skills into a single store using `halo init`. Launched `halo codex` without arguments in a real PTY. A pasted prompt reached the local provider with project instructions and a skill description. |
| TestCodexClient | Codex read an editor change mid-turn. The harness observed the agent write before completing the turn. FSEvents and kqueue fired. A separate session omitted the markers. Git staged exactly two files, committed, switched branches and passed fsck. |
| TestWorkspace | Independent handles in the root and `src/` passed all 20 immediate reads and notifications for write, create, remove, rename and atomic replacement in both directions. The 100 rapid checks passed. |
| TestResume | The old conversation retained its guidance and skills after store changes and manual compaction of a short history. A fresh one loaded the new version. |
| TestNested | Reading `src/code` from the root did not add `src/AGENTS.md`, matching a conventional checkout. Launching Codex in `src/` loaded both ancestors. |
| TestCapability | Only the experimental schema exposed `selectedCapabilityRoots`. Other versions remain untested. |
| TestProjection and TestSkillAssets | Only canonical instructions and skills appeared in the snapshot. A synthetic executable ran and text assets stayed non-executable. |

## Filesystem boundary

In TestManagedWrite, a shell command wrote a real `AGENTS.md`. Git reported
the new file as untracked in the clean fixture. The store was unchanged. Halo checks for root
collisions before and after launch, reports the conflict and leaves the
file in place. These checks cannot prevent temporary writes.

TestProtected uses a separate fixture-only [permission profile](https://developers.openai.com/codex/permissions/)
extending `:workspace` with read-only rules for all three canonical names.
Code remained editable. Direct writes and atomic replacement of managed
files were blocked. The Halo CLI keeps the user's permission profile.
Use `halo edit` to change the underlying context.

## Cost and verification limits

TestScan checks the exact modified filename on 10,000 tracked files.
The local runs gave the following times in milliseconds.

| Trial | Git diff, three runs | Median | 100 small reads, three runs | Median |
|---|---|---:|---|---:|
| Go 1.27.4 | 309, 147, 89 | 147 | 28, 30, 34 | 30 |
| Go 1.27.5 via mise | 164, 135, 110 | 135 | 50, 40, 28 | 40 |
| Go 1.27.5, lifecycle validation | 126, 117, 120 | 120 | 68, 59, 68 | 68 |
| Go 1.27.5, CLI integration | 97, 84, 78 | 84 | 40, 33, 39 | 39 |
| Go 1.27.5, canonical context | 324, 67, 65 | 67 | 31, 25, 23 | 25 |
| Go 1.27.5, native default | 126, 126, 156 | 126 | 55, 48, 56 | 55 |
| Go 1.27.5, native only | 120, 111, 149 | 120 | 974, 1517, 1268 | 1268 |

These are ordinary APFS operations. The measurements exclude context
composition and client startup. The first native-only run timed out during
fixture setup (`git add`). The retry completed after the parallel builds
finished. The variation in read times merits a controlled rerun before
drawing performance conclusions.
