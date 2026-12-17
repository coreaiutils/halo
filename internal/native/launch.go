package native

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/registry"
)

// CheckRoot reports managed names that would shadow external context.
func CheckRoot(repo string) error {
	var paths []string
	for _, name := range agents.CanonicalManaged {
		_, err := os.Lstat(filepath.Join(repo, name))
		if err == nil {
			paths = append(paths, name)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if len(paths) != 0 {
		return fmt.Errorf("reserved paths in project root (left untouched): %s", strings.Join(paths, ", "))
	}
	return nil
}

func validateArgs(args []string) error {
	for _, arg := range args {
		flag, _, _ := strings.Cut(arg, "=")
		switch flag {
		case "--last", "--ephemeral", "--worktree", "-C", "--cd", "--remote", "--remote-auth-token-env":
			return fmt.Errorf("native Codex cannot combine %s with a local managed session", flag)
		}
		if strings.HasPrefix(flag, "-C") {
			return errors.New("native Codex uses the repository root")
		}
	}
	if len(args) > 0 && slices.Contains([]string{"resume", "fork", "review", "app-server"}, args[0]) {
		return fmt.Errorf("unsupported native subcommand %q. Use halo codex --resume ID to resume", args[0])
	}
	return nil
}

// Launch runs Codex directly in the repository with external context.
func Launch(home string, e registry.Entry, resume string, skillFlags, args []string) error {
	if err := CheckRoot(e.RealPath); err != nil {
		return err
	}
	if _, err := exec.LookPath(string(agents.Codex)); err != nil {
		return err
	}
	base, err := sessionBase(home, e)
	if err != nil {
		return err
	}
	batch := len(args) > 0 && (args[0] == "exec" || args[0] == "e")
	if batch {
		args = args[1:]
	}
	if err := validateArgs(args); err != nil {
		return err
	}
	id, _, err := openSession(base, e, resume, skillFlags)
	if err != nil {
		// A failed setup command is a Halo error. Only the final agent's
		// exit status should propagate through runExit.
		return fmt.Errorf("native context: %v", err)
	}
	flags := slices.Clone(skillFlags)
	if batch {
		flags = append(flags, "exec")
	}
	flags = append(flags, "resume", id)
	fmt.Fprintf(os.Stderr, "halo: native context. Resume with halo codex --resume %s\n", id)
	fmt.Fprintln(os.Stderr, "halo: commands write directly to the checkout, including managed paths. Repeat any client restrictions on resume.")
	cmd := exec.Command(string(agents.Codex), append(flags, args...)...)
	cmd.Dir = e.RealPath
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err = cmd.Run()
	if conflict := CheckRoot(e.RealPath); conflict != nil {
		if err == nil {
			return conflict
		}
		fmt.Fprintln(os.Stderr, "halo:", conflict)
	}
	return err
}
