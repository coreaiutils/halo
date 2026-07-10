// Command halo keeps a repository's AI-context files (CLAUDE.md, .claude/) out
// of the repo entirely, storing them under ~/.halo and presenting them to Claude
// Code through a FUSE union mount. The real working tree stays pristine.
package main

import (
	"github.com/alecthomas/kong"
)

// CLI is the halo command tree. Each subcommand lives in its own file and
// implements a Run() method that kong dispatches to.
type CLI struct {
	Init   InitCmd   `cmd:"" help:"Register the current repo; move any existing CLAUDE.md/.claude into the store."`
	Claude ClaudeCmd `cmd:"" help:"Mount the union and launch claude inside it."`
	Mount  MountCmd  `cmd:"" help:"Mount the union and leave it running (detached)."`
	Umount UmountCmd `cmd:"" aliases:"unmount" help:"Tear down the current repo's mount."`
	Edit   EditCmd   `cmd:"" help:"Open the store (CLAUDE.md/.claude) in $EDITOR."`
	Status StatusCmd `cmd:"" aliases:"ls" help:"List managed repos and mount state."`
	Doctor DoctorCmd `cmd:"" help:"Check FUSE engine, claude, and per-repo health."`
	Skills SkillsCmd `cmd:"" help:"Manage the halo-managed skills library and per-repo skill selection."`
	Serve  ServeCmd  `cmd:"" name:"__serve" hidden:"" help:"Internal: blocking server for a detached mount."`
}

func main() {
	cli := &CLI{}
	ctx := kong.Parse(cli,
		kong.Name("halo"),
		kong.Description("invisible AI context for Claude Code"),
		kong.UsageOnError(),
	)
	ctx.FatalIfErrorf(ctx.Run())
}
