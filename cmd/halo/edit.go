package main

import (
	"cmp"
	"os"
	"os/exec"
)

// EditCmd opens the current repo's AI-context store in $EDITOR.
type EditCmd struct{}

func (EditCmd) Run() error {
	ctx, err := load()
	if err != nil {
		return err
	}
	editor := cmp.Or(os.Getenv("EDITOR"), "vi")
	cmd := exec.Command(editor, ctx.entry.Store)
	if _, err := exec.LookPath(editor); err != nil {
		// Not an executable by itself: let the shell split off its arguments.
		cmd = exec.Command("sh", "-c", editor+` "$@"`, editor, ctx.entry.Store)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	return cmd.Run()
}
