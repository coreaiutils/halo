// Command halo keeps AI-agent context files out of the repo entirely, storing
// them canonically under ~/.halo and presenting them through a FUSE union mount.
package main

import (
	"github.com/alecthomas/kong"
)

// CLI is the halo command tree. Each subcommand lives in its own file and
// implements a Run() method that kong dispatches to.
type CLI struct {
	Store  StoreCmd  `cmd:"" help:"Manage ordered context stores and conflicts."`
	Init   InitCmd   `cmd:"" help:"Register the current repo with canonical context (AGENTS.md / .agents)."`
	Claude ClaudeCmd `cmd:"" help:"Mount the union and launch claude inside it."`
	Codex  CodexCmd  `cmd:"" help:"Mount the union and launch codex inside it."`
	Run    RunCmd    `cmd:"" help:"Mount the union and launch any CLI agent or command inside it."`
	Mount  MountCmd  `cmd:"" help:"Mount the union and leave it running (detached)."`
	Umount UmountCmd `cmd:"" aliases:"unmount" help:"Tear down the current repo's mount."`
	Edit   EditCmd   `cmd:"" help:"Open the current repo's AI-context store in $EDITOR."`
	Status StatusCmd `cmd:"" aliases:"ls" help:"List managed repos, enabled agents, and mount state."`
	Doctor DoctorCmd `cmd:"" help:"Check FUSE, agent executables, and per-repo health."`
	Skills SkillsCmd `cmd:"" help:"Choose which skills each agent sees, per repo."`
	UI     UICmd     `cmd:"" help:"Launch the native Halo desktop application."`
	Serve  ServeCmd  `cmd:"" name:"__serve" hidden:"" help:"Internal: blocking server for a detached mount."`
}

func main() {
	cli := &CLI{}
	ctx := kong.Parse(cli,
		kong.Name("halo"),
		kong.Description("invisible canonical AI context (AGENTS.md / .agents) for Claude Code, Codex, and any CLI agent"),
		kong.UsageOnError(),
	)
	ctx.FatalIfErrorf(ctx.Run())
}
