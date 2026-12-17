// Command halo delivers canonical context to Codex in the original checkout.
package main

import (
	"github.com/alecthomas/kong"
)

// CLI is the halo command tree. Each subcommand lives in its own file and
// implements a Run() method that kong dispatches to.
type CLI struct {
	Store  StoreCmd  `cmd:"" help:"Manage ordered context stores and conflicts."`
	Init   InitCmd   `cmd:"" help:"Register the current repo with canonical context (AGENTS.md / .agents)."`
	Codex  CodexCmd  `cmd:"" help:"Launch Codex in the original checkout with native context."`
	Edit   EditCmd   `cmd:"" help:"Open the current repo's AI-context store in $EDITOR."`
	Status StatusCmd `cmd:"" aliases:"ls" help:"List managed repositories and their context stores."`
	Doctor DoctorCmd `cmd:"" help:"Check Codex native capabilities and repository health."`
	Skills SkillsCmd `cmd:"" help:"Choose which skills each agent sees, per repo."`
	UI     UICmd     `cmd:"" help:"Launch the native Halo desktop application."`
}

func main() {
	cli := &CLI{}
	ctx := kong.Parse(cli,
		kong.Name("halo"),
		kong.Description("Native Codex context (AGENTS.md / .agents) outside your checkout"),
		kong.UsageOnError(),
	)
	ctx.FatalIfErrorf(ctx.Run())
}
