//go:build nativeprobe && (darwin || linux) && cgo

package native

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/registry"
)

func buildHalo(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "halo")
	build := exec.Command("go", "build", "-o", bin, "../../cmd/halo")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v %.300s", err, b)
	}
	return bin
}

// Exercise registration through the same CLI that will start the session.
func (c *capture) register(t *testing.T, bin string, shared bool) {
	t.Helper()
	run := func(args ...string) {
		t.Helper()
		if out, err := c.command(t, bin, args...).CombinedOutput(); err != nil {
			t.Fatalf("halo %v: %v %.300s", args, err, out)
		}
	}
	team := c.entry.Stores[0]
	must(t, os.Rename(c.entry.Store+"/AGENTS.md", c.repo+"/AGENTS.md"))
	if !shared {
		must(t, os.Rename(team+"/.agents", c.repo+"/.agents"))
	}
	run("init")
	if shared {
		run("store", "policy", "append")
		run("store", "add", team)
		run("store", "reorder", "2", "1")
	}
	if status := c.git(t, "status", "--porcelain"); status != "" {
		t.Fatalf("dirty checkout after registration: %s", status)
	}
	for _, name := range reserved {
		if _, err := os.Lstat(filepath.Join(c.repo, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected checkout path after init: %s", name)
		}
	}
	data, err := os.ReadFile(c.home + "/.halo/registry.json")
	must(t, err)
	var reg registry.Registry
	must(t, json.Unmarshal(data, &reg))
	entry, ok := reg.ByRealPath(c.repo)
	if !ok {
		t.Fatal("init did not register the project")
	}
	c.entry = entry
	spec, err := agents.Get(agents.Codex)
	must(t, err)
	c.filtered(t)
	must(t, write(c.home+"/.halo/"+spec.RulesFile, []byte(`{"rules":[{"match":"go.mod","skills":["shown-canary"]}]}`)))
	cfg := c.home + "/.codex/config.toml"
	old, err := os.ReadFile(cfg)
	must(t, err)
	must(t, write(cfg, append(fmt.Appendf(nil, "model=\"gpt-5.4\"\nmodel_provider=\"fixture\"\nmodel_providers.fixture={name=\"Local\",base_url=\"%s/v1\",wire_api=\"responses\",request_max_retries=0,stream_max_retries=0}\nfeatures.plugins=false\n", c.url), old...)))
}

// Build the actual command. Codex inherits only a fixture home and a
// loopback provider. No test-side context options are added to the CLI.
func TestNativeCLI(t *testing.T) {
	bin := buildHalo(t)
	c := record(t)
	c.register(t, bin, true)
	launch := func(id, msg string) (string, error) {
		t.Helper()
		args := []string{"codex"}
		if id != "" {
			args = append(args, "--resume", id)
		}
		args = append(args, "--", "exec", msg)
		cmd := c.command(t, bin, args...)
		var diag bytes.Buffer
		cmd.Stderr = &diag
		err := cmd.Run()
		if err != nil {
			return "", fmt.Errorf("session launch failed: %w %.500s", err, diag.String())
		}
		m := regexp.MustCompile(`halo codex --resume ([a-f0-9-]{36})`).FindStringSubmatch(diag.String())
		if len(m) != 2 {
			return "", fmt.Errorf("missing session ID: %.280s", diag.String())
		}
		return m[1], nil
	}
	id, err := launch("", "FIRST_CLI READ_SKILL_NOW")
	must(t, err)
	require(t, c.find("FIRST_CLI"), description, "TEAM_CANARY\\n\\nPROJECT_CANARY", "FILTER_SHOWN")
	if strings.Contains(c.find("FIRST_CLI"), "FILTER_HIDDEN") {
		t.Error("unexpected hidden skill")
	}
	require(t, c.find(body), body)
	c.update(t)
	second, err := launch(id, "SECOND_CLI WRITE_CODE")
	must(t, err)
	if second != id {
		t.Fatal("session changed")
	}
	s := c.find("SECOND_CLI")
	require(t, s, "FIRST_CLI", "PROJECT_CANARY")
	if strings.Contains(s, "UPDATED_CANARY") {
		t.Fatal("unintended refresh")
	}
	b, err := os.ReadFile(c.repo + "/agent.txt")
	must(t, err)
	if strings.TrimSpace(string(b)) != "halo" {
		t.Fatal("missing code edit")
	}
	fresh, err := launch("", "FRESH_CLI")
	must(t, err)
	current := c.find("FRESH_CLI")
	require(t, current, "UPDATED_CANARY", "NEW_DESCRIPTION")
	if fresh == id || strings.Contains(current, "PROJECT_CANARY") {
		t.Fatal("fresh conversation reused old instructions")
	}
	for _, name := range reserved {
		if _, err := os.Lstat(c.repo + "/" + name); !os.IsNotExist(err) {
			t.Errorf("unexpected checkout path %s", name)
		}
	}
	t.Run("errors", func(t *testing.T) {
		for _, args := range [][]string{{"run", "--", "true"}, {"mount"}, {"umount"}, {"unmount"}, {"__serve", "test"}, {"claude"}, {"init", "--agent", "claude"}, {"skills", "global", "add", "--agent", "claude", "example"}} {
			if err := c.command(t, bin, args...).Run(); err == nil {
				t.Fatalf("accepted retired command %q", args)
			}
		}
		fake := t.TempDir()
		must(t, os.WriteFile(fake+"/codex", []byte("#!/bin/sh\nprintf script > AGENTS.md\nexit 42\n"), 0700))
		run := func(want int, args ...string) string {
			t.Helper()
			cmd := c.command(t, bin, append([]string{"codex"}, args...)...)
			cmd.Env = append(cmd.Env, "PATH="+fake+":"+os.Getenv("PATH"))
			b, err := cmd.CombinedOutput()
			if err == nil || cmd.ProcessState.ExitCode() != want {
				t.Fatalf("args=%q status=%v %.200s", args, err, b)
			}
			return string(b)
		}
		require(t, run(80, "--lite"), "unknown flag")
		require(t, run(80, "--fuse-only"), "unknown flag")
		require(t, run(1, "--resume", sessionID), "cannot resume native Codex session")
		require(t, run(42, "--native", "--resume", id), "left untouched): AGENTS.md")
		must(t, write(c.repo+"/AGENTS.md", []byte("keep")))
		require(t, run(1), "left untouched): AGENTS.md")
		data, err := os.ReadFile(c.repo + "/AGENTS.md")
		must(t, err)
		if string(data) != "keep" {
			t.Fatal("preexisting file overwritten")
		}
	})
}
