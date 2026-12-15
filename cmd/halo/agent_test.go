package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/registry"
	"github.com/alexrios/halo/internal/skills"
)

// repoDir returns a temp dir under the canonical path halo itself resolves a
// repo to. On macOS t.TempDir() lives under /var, a symlink to /private/var,
// so registering the raw path would never match what load() looks up.
func repoDir(t *testing.T) string {
	t.Helper()
	dir, err := canonical(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRunCodexLite(t *testing.T) {
	repo := repoDir(t)
	haloHome := t.TempDir()
	userHome := t.TempDir()
	binDir := t.TempDir()
	result := filepath.Join(t.TempDir(), "result")
	t.Chdir(repo)
	t.Setenv("HALO_HOME", haloHome)
	t.Setenv("HOME", userHome)
	t.Setenv("HALO_TEST_RESULT", result)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	codex := filepath.Join(binDir, "codex")
	script := `#!/bin/sh
test -L AGENTS.md || exit 20
{
  pwd
  printf '%s\n' "$@"
} > "$HALO_TEST_RESULT"
`
	if err := os.WriteFile(codex, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	id := registry.ID(repo)
	storeDir := registry.StorePath(haloHome, id)
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "AGENTS.md"), []byte("# Test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := registry.Update(func(reg *registry.Registry) error {
		reg.Put(registry.Entry{
			ID:       id,
			RealPath: repo,
			Store:    storeDir,
			Mount:    registry.MountPath(haloHome, id),
			Agents:   []string{"codex"},
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := runAgent(agents.Codex, true, false, []string{"alpha", "two words"}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{repo, "alpha", "two words"}
	if got := strings.Split(strings.TrimSpace(string(data)), "\n"); !reflect.DeepEqual(got, want) {
		t.Fatalf("child output = %v, want %v", got, want)
	}
	if _, err := os.Lstat(filepath.Join(repo, "AGENTS.md")); !os.IsNotExist(err) {
		t.Fatalf("lite-mode AGENTS.md was not cleaned up: %v", err)
	}
}

func TestRunClaudeLiteProjectsAgentsMD(t *testing.T) {
	repo := repoDir(t)
	haloHome := t.TempDir()
	userHome := t.TempDir()
	binDir := t.TempDir()
	result := filepath.Join(t.TempDir(), "result")
	t.Chdir(repo)
	t.Setenv("HALO_HOME", haloHome)
	t.Setenv("HOME", userHome)
	t.Setenv("HALO_TEST_RESULT", result)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	claude := filepath.Join(binDir, "claude")
	script := `#!/bin/sh
test -L AGENTS.md || exit 20
test -L CLAUDE.md || exit 21
cat CLAUDE.md > "$HALO_TEST_RESULT"
`
	if err := os.WriteFile(claude, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	id := registry.ID(repo)
	storeDir := registry.StorePath(haloHome, id)
	if err := os.MkdirAll(storeDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "AGENTS.md"), []byte("# Canonical\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := registry.Update(func(reg *registry.Registry) error {
		reg.Put(registry.Entry{
			ID:       id,
			RealPath: repo,
			Store:    storeDir,
			Mount:    registry.MountPath(haloHome, id),
			Agents:   []string{"claude", "codex"},
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := runAgent(agents.Claude, true, false, nil); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "# Canonical\n" {
		t.Fatalf("projected CLAUDE.md = %q, want # Canonical\\n", data)
	}
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if _, err := os.Lstat(filepath.Join(repo, name)); !os.IsNotExist(err) {
			t.Fatalf("lite-mode %s was not cleaned up: %v", name, err)
		}
	}
}

func TestRunGenericCommandLite(t *testing.T) {
	repo := repoDir(t)
	haloHome := t.TempDir()
	binDir := t.TempDir()
	result := filepath.Join(t.TempDir(), "result")
	t.Chdir(repo)
	t.Setenv("HALO_HOME", haloHome)
	t.Setenv("HALO_TEST_RESULT", result)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	tool := filepath.Join(binDir, "my-agent")
	script := `#!/bin/sh
test -L AGENTS.md || exit 20
printf '%s\n' "$@" > "$HALO_TEST_RESULT"
`
	if err := os.WriteFile(tool, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := (&InitCmd{}).Run(); err != nil {
		t.Fatal(err)
	}
	if err := (&RunCmd{Lite: true, Command: "my-agent", Args: []string{"--flag", "val"}}).Run(); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Split(strings.TrimSpace(string(data)), "\n"); !reflect.DeepEqual(got, []string{"--flag", "val"}) {
		t.Fatalf("my-agent args = %v, want [--flag val]", got)
	}
}

func TestInitDefaultsToAllAndCanonicalStore(t *testing.T) {
	repo := repoDir(t)
	haloHome := t.TempDir()
	t.Chdir(repo)
	t.Setenv("HALO_HOME", haloHome)
	if err := os.MkdirAll(filepath.Join(repo, ".git", "info"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := (&InitCmd{}).Run(); err != nil {
		t.Fatal(err)
	}
	reg, err := registry.Load()
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := reg.ByRealPath(repo)
	if !ok {
		t.Fatal("repo not registered")
	}
	if !reflect.DeepEqual(entry.Agents, []string{"claude", "codex"}) {
		t.Fatalf("agents after default init = %v, want [claude codex]", entry.Agents)
	}
	if _, err := os.Stat(filepath.Join(entry.Store, "AGENTS.md")); err != nil {
		t.Fatalf("canonical AGENTS.md not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(entry.Store, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatalf("CLAUDE.md should not be duplicated in canonical store, err=%v", err)
	}
	exclude, err := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AGENTS.md", "AGENTS.override.md", ".agents", "CLAUDE.md", ".claude"} {
		if !strings.Contains(string(exclude), "\n"+name+"\n") {
			t.Errorf("exclude missing %q:\n%s", name, exclude)
		}
	}
}

func TestInitPromotesLoneClaudeMDToCanonical(t *testing.T) {
	repo := repoDir(t)
	haloHome := t.TempDir()
	t.Chdir(repo)
	t.Setenv("HALO_HOME", haloHome)
	if err := os.WriteFile(filepath.Join(repo, "CLAUDE.md"), []byte("# From Claude\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := (&InitCmd{}).Run(); err != nil {
		t.Fatal(err)
	}
	reg, err := registry.Load()
	if err != nil {
		t.Fatal(err)
	}
	entry, _ := reg.ByRealPath(repo)
	if data, err := os.ReadFile(filepath.Join(entry.Store, "AGENTS.md")); err != nil || string(data) != "# From Claude\n" {
		t.Fatalf("promoted AGENTS.md = %q,%v, want # From Claude\\n", data, err)
	}
	if _, err := os.Lstat(filepath.Join(entry.Store, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatalf("store/CLAUDE.md should have been promoted to AGENTS.md, err=%v", err)
	}
}

func TestInitAddsCodexThenClaude(t *testing.T) {
	repo := repoDir(t)
	haloHome := t.TempDir()
	t.Chdir(repo)
	t.Setenv("HALO_HOME", haloHome)
	if err := os.MkdirAll(filepath.Join(repo, ".git", "info"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("# Existing Codex\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := (&InitCmd{Agent: "codex"}).Run(); err != nil {
		t.Fatal(err)
	}
	reg, err := registry.Load()
	if err != nil {
		t.Fatal(err)
	}
	entry, ok := reg.ByRealPath(repo)
	if !ok {
		t.Fatal("repo not registered")
	}
	if !reflect.DeepEqual(entry.Agents, []string{"codex"}) {
		t.Fatalf("agents after Codex init = %v, want [codex]", entry.Agents)
	}
	if data, err := os.ReadFile(filepath.Join(entry.Store, "AGENTS.md")); err != nil || string(data) != "# Existing Codex\n" {
		t.Fatalf("stored AGENTS.md = %q,%v", data, err)
	}

	if err := (&InitCmd{Agent: "claude"}).Run(); err != nil {
		t.Fatal(err)
	}
	reg, err = registry.Load()
	if err != nil {
		t.Fatal(err)
	}
	entry, _ = reg.ByRealPath(repo)
	if !reflect.DeepEqual(entry.Agents, []string{"claude", "codex"}) {
		t.Fatalf("agents after incremental init = %v, want [claude codex]", entry.Agents)
	}
	// Adding Claude does NOT create a duplicate CLAUDE.md when AGENTS.md exists.
	if _, err := os.Stat(filepath.Join(entry.Store, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatalf("duplicate CLAUDE.md should not be created, err=%v", err)
	}
	exclude, err := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"CLAUDE.md", ".claude", "AGENTS.md", "AGENTS.override.md", ".agents"} {
		if !strings.Contains(string(exclude), "\n"+name+"\n") {
			t.Errorf("exclude missing %q:\n%s", name, exclude)
		}
	}
}

func TestRunAgentRequiresOptIn(t *testing.T) {
	repo := repoDir(t)
	haloHome := t.TempDir()
	t.Chdir(repo)
	t.Setenv("HALO_HOME", haloHome)

	id := registry.ID(repo)
	if err := registry.Update(func(reg *registry.Registry) error {
		reg.Put(registry.Entry{
			ID:       id,
			RealPath: repo,
			Store:    registry.StorePath(haloHome, id),
			Mount:    registry.MountPath(haloHome, id),
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	err := runAgent(agents.Codex, true, false, nil)
	if err == nil || !strings.Contains(err.Error(), "halo init --agent codex") {
		t.Fatalf("runAgent disabled Codex error = %v", err)
	}
}

// installSkill writes a minimal skill dir under the fake user home.
func installSkill(t *testing.T, userHome, rel, name string) string {
	t.Helper()
	dir := filepath.Join(userHome, rel, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "SKILL.md")
	if err := os.WriteFile(path, []byte("---\nname: "+name+"\ndescription: test\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSkillArgs(t *testing.T) {
	repo := t.TempDir()
	haloHome := t.TempDir()
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	ctx := &repoContext{home: haloHome, repo: repo, entry: registry.Entry{ID: "repo-id"}}
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	claude, _ := agents.Get(agents.Claude)
	codex, _ := agents.Get(agents.Codex)
	for _, name := range []string{"golang", "always", "unrelated"} {
		installSkill(t, userHome, ".claude/skills", name)
	}
	golangCodex := installSkill(t, userHome, ".agents/skills", "golang")
	unrelatedCodex := installSkill(t, userHome, ".codex/skills", "unrelated")

	t.Run("no rules file is a no-op", func(t *testing.T) {
		for _, spec := range []agents.Spec{claude, codex} {
			got, err := skillArgs(ctx, spec, []string{"x"})
			if err != nil || !reflect.DeepEqual(got, []string{"x"}) {
				t.Fatalf("%s: skillArgs = %v,%v, want [x],nil", spec.Kind, got, err)
			}
		}
	})

	rules := `{"rules":[{"match":"go.mod","skills":["golang"]}]}`
	for _, spec := range []agents.Spec{claude, codex} {
		if err := os.WriteFile(agentRulesPath(haloHome, spec), []byte(rules), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := skills.SaveGlobal(agentGlobalPath(haloHome, claude), []string{"always"}); err != nil {
		t.Fatal(err)
	}

	t.Run("claude shows selected and hides the rest via --settings", func(t *testing.T) {
		got, err := skillArgs(ctx, claude, []string{"x"})
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 3 || got[0] != "--settings" || got[2] != "x" {
			t.Fatalf("skillArgs = %v, want [--settings <file> x]", got)
		}
		data, err := os.ReadFile(got[1])
		if err != nil {
			t.Fatal(err)
		}
		var settings struct {
			SkillOverrides map[string]string `json:"skillOverrides"`
		}
		if err := json.Unmarshal(data, &settings); err != nil {
			t.Fatal(err)
		}
		if want := map[string]string{"golang": "on", "always": "on", "unrelated": "off"}; !reflect.DeepEqual(settings.SkillOverrides, want) {
			t.Fatalf("skillOverrides = %v, want %v", settings.SkillOverrides, want)
		}
	})

	t.Run("claude leaves an explicit --settings alone", func(t *testing.T) {
		args := []string{"--settings=mine.json"}
		got, err := skillArgs(ctx, claude, args)
		if err == nil || !reflect.DeepEqual(got, args) {
			t.Fatalf("skillArgs = %v,%v, want args unchanged and an error", got, err)
		}
	})

	t.Run("codex enables selected and disables the rest via -c", func(t *testing.T) {
		got, err := skillArgs(ctx, codex, []string{"exec"})
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"-c", `skills.config=[{path="` + golangCodex + `",enabled=true},{path="` + unrelatedCodex + `",enabled=false}]`, "exec"}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("skillArgs = %v, want %v", got, want)
		}
	})

	t.Run("codex rejects name-only", func(t *testing.T) {
		if err := os.WriteFile(agentRulesPath(haloHome, codex), []byte(`{"hide":"name-only","rules":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := skillArgs(ctx, codex, nil); err == nil {
			t.Fatal("skillArgs should reject name-only for codex")
		}
	})
}
