package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alecthomas/kong"
	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/registry"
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

func TestNativeCLIParsing(t *testing.T) {
	parse := func(args ...string) (*CLI, error) {
		t.Helper()
		cli := &CLI{}
		parser, err := kong.New(cli)
		if err != nil {
			t.Fatal(err)
		}
		_, err = parser.Parse(args)
		return cli, err
	}
	for _, args := range [][]string{
		{"run", "true"}, {"mount"}, {"umount"}, {"unmount"}, {"__serve", "id"},
		{"codex", "--lite"}, {"codex", "--fuse-only"},
	} {
		if _, err := parse(args...); err == nil {
			t.Errorf("accepted retired command %q", args)
		}
	}
	for _, args := range [][]string{
		{"codex"}, {"codex", "--resume", "id"}, {"codex", "--native", "--resume", "id"},
		{"codex", "--", "--model", "model", "two words"}, {"codex", "exec", "--json", "task"},
	} {
		if _, err := parse(args...); err != nil {
			t.Errorf("%q: %v", args, err)
		}
	}
}

func TestNativeFailureNeverExposesContext(t *testing.T) {
	repo, home := repoDir(t), t.TempDir()
	t.Chdir(repo)
	t.Setenv("HOME", home)
	t.Setenv("HALO_HOME", filepath.Join(home, ".halo"))
	t.Setenv("PATH", home+":/bin:/usr/bin")
	if err := (&InitCmd{}).Run(); err != nil {
		t.Fatal(err)
	}
	// An old client supports schema export but lacks external skill roots.
	script := `#!/bin/sh
if [ "$2" = generate-json-schema ]; then
  mkdir "$5/v2"
  echo '{"properties":{}}' > "$5/v2/ThreadStartParams.json"
else
  touch unexpected-launch
fi
`
	if err := os.WriteFile(filepath.Join(home, "codex"), []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	cmd := CodexCmd{}
	if err := cmd.Run(); err == nil || !strings.Contains(err.Error(), "selectedCapabilityRoots") {
		t.Fatalf("expected schema error, got %v", err)
	}
	for _, name := range []string{"AGENTS.md", "AGENTS.override.md", ".agents", "unexpected-launch"} {
		if _, err := os.Lstat(filepath.Join(repo, name)); !os.IsNotExist(err) {
			t.Errorf("unexpected %s after failure: %v", name, err)
		}
	}
}

func TestInitDefaultsToCanonicalStore(t *testing.T) {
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
	if !reflect.DeepEqual(entry.Agents, []string{"codex"}) {
		t.Fatalf("agents after default init = %v, want [codex]", entry.Agents)
	}
	if _, err := os.Stat(filepath.Join(entry.Store, "AGENTS.md")); err != nil {
		t.Fatalf("canonical AGENTS.md not created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(entry.Store, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Fatalf("CLAUDE.md should not be duplicated in canonical store, err=%v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, ".git", "info", "exclude")); !os.IsNotExist(err) {
		t.Fatalf("unexpected Git exclusions after init: %v", err)
	}
}

func TestInitLeavesUnmanagedFilesAlone(t *testing.T) {
	repo := repoDir(t)
	t.Chdir(repo)
	t.Setenv("HALO_HOME", t.TempDir())
	for _, dir := range []string{".git/info", ".claude", ".agents/skills"} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"CLAUDE.md", ".claude/settings.json", "AGENTS.override.md"} {
		if err := os.WriteFile(name, []byte(name), 0600); err != nil {
			t.Fatal(err)
		}
	}
	const existing = "# existing rules\nAGENTS.md\nlocal-only\n"
	if err := os.WriteFile(".git/info/exclude", []byte(existing), 0600); err != nil {
		t.Fatal(err)
	}
	if err := (&InitCmd{Agent: "claude"}).Run(); err == nil {
		t.Fatal("accepted a retired agent")
	}
	if err := (&InitCmd{}).Run(); err != nil {
		t.Fatal(err)
	}
	ctx, err := load()
	if err != nil {
		t.Fatal(err)
	}
	exclude, err := os.ReadFile(".git/info/exclude")
	if err != nil {
		t.Fatal(err)
	}
	if string(exclude) != existing {
		t.Fatalf("unexpected Git exclusions: %s", exclude)
	}
	for _, name := range []string{"CLAUDE.md", ".claude/settings.json"} {
		if b, err := os.ReadFile(name); err != nil || string(b) != name {
			t.Errorf("changed %s", name)
		}
		if _, err := os.Lstat(filepath.Join(ctx.entry.Store, name)); !os.IsNotExist(err) {
			t.Errorf("copied %s", name)
		}
	}
	if b, err := os.ReadFile(filepath.Join(ctx.entry.Store, "AGENTS.md")); err != nil || string(b) != agents.CanonicalScaffold {
		t.Fatalf("unexpected starter %q: %v", b, err)
	}
	for _, name := range []string{"AGENTS.override.md", ".agents/skills"} {
		if _, err := os.Stat(filepath.Join(ctx.entry.Store, name)); err != nil {
			t.Fatal(err)
		}
	}
}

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

func TestSkillFlags(t *testing.T) {
	repo := t.TempDir()
	haloHome := t.TempDir()
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	ctx := &repoContext{home: haloHome, repo: repo, entry: registry.Entry{ID: "repo-id"}}
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module test\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	codex, _ := agents.Get(agents.Codex)
	golangCodex := installSkill(t, userHome, ".agents/skills", "golang")
	unrelatedCodex := installSkill(t, userHome, ".codex/skills", "unrelated")

	t.Run("no rules file is a no-op", func(t *testing.T) {
		got, err := skillFlags(ctx, codex)
		if err != nil || len(got) != 0 {
			t.Fatalf("skillFlags = %v,%v, want no flags", got, err)
		}
	})

	rules := `{"rules":[{"match":"go.mod","skills":["golang"]}]}`
	if err := os.WriteFile(agentRulesPath(haloHome, codex), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("codex enables selected and disables the rest via -c", func(t *testing.T) {
		got, err := skillFlags(ctx, codex)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"-c", `skills.config=[{path="` + golangCodex + `",enabled=true},{path="` + unrelatedCodex + `",enabled=false}]`}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("skillFlags = %v, want %v", got, want)
		}
	})

	t.Run("codex rejects name-only", func(t *testing.T) {
		if err := os.WriteFile(agentRulesPath(haloHome, codex), []byte(`{"hide":"name-only","rules":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := skillFlags(ctx, codex); err == nil {
			t.Fatal("skillFlags should reject name-only for codex")
		}
	})
}
