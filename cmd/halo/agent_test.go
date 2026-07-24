package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/registry"
	"github.com/alexrios/halo/internal/skills"
)

func TestRunCodexLite(t *testing.T) {
	repo := t.TempDir()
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

func TestRunKimiLite(t *testing.T) {
	repo := t.TempDir()
	haloHome := t.TempDir()
	userHome := t.TempDir()
	binDir := t.TempDir()
	result := filepath.Join(t.TempDir(), "result")
	t.Chdir(repo)
	t.Setenv("HALO_HOME", haloHome)
	t.Setenv("HOME", userHome)
	t.Setenv("HALO_TEST_RESULT", result)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	kimi := filepath.Join(binDir, "kimi")
	script := `#!/bin/sh
test -L AGENTS.md || exit 20
test -L .kimi || exit 21
{
  pwd
  printf '%s\n' "$@"
} > "$HALO_TEST_RESULT"
`
	if err := os.WriteFile(kimi, []byte(script), 0o755); err != nil {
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
	if err := os.Mkdir(filepath.Join(storeDir, ".kimi"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := registry.Update(func(reg *registry.Registry) error {
		reg.Put(registry.Entry{
			ID:       id,
			RealPath: repo,
			Store:    storeDir,
			Mount:    registry.MountPath(haloHome, id),
			Agents:   []string{"kimi"},
		})
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	if err := runAgent(agents.Kimi, true, false, []string{"alpha", "two words"}); err != nil {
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
	for _, name := range []string{"AGENTS.md", ".kimi"} {
		if _, err := os.Lstat(filepath.Join(repo, name)); !os.IsNotExist(err) {
			t.Fatalf("lite-mode %s was not cleaned up: %v", name, err)
		}
	}
}

func TestInitKimiOnly(t *testing.T) {
	repo := t.TempDir()
	haloHome := t.TempDir()
	t.Chdir(repo)
	t.Setenv("HALO_HOME", haloHome)
	if err := os.MkdirAll(filepath.Join(repo, ".git", "info"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("# Existing Kimi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(repo, ".kimi"), 0o755); err != nil {
		t.Fatal(err)
	}

	if err := (&InitCmd{Agent: "kimi"}).Run(); err != nil {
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
	if !reflect.DeepEqual(entry.Agents, []string{"kimi"}) {
		t.Fatalf("agents after Kimi init = %v, want [kimi]", entry.Agents)
	}
	if data, err := os.ReadFile(filepath.Join(entry.Store, "AGENTS.md")); err != nil || string(data) != "# Existing Kimi\n" {
		t.Fatalf("stored AGENTS.md = %q,%v", data, err)
	}
	if _, err := os.Stat(filepath.Join(entry.Store, ".kimi")); err != nil {
		t.Fatalf("stored .kimi missing: %v", err)
	}
	exclude, err := os.ReadFile(filepath.Join(repo, ".git", "info", "exclude"))
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"AGENTS.md", ".kimi"} {
		if !strings.Contains(string(exclude), "\n"+name+"\n") {
			t.Errorf("exclude missing %q:\n%s", name, exclude)
		}
	}
}

func TestInitAddsCodexThenClaude(t *testing.T) {
	repo := t.TempDir()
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
	if _, err := os.Stat(filepath.Join(entry.Store, "CLAUDE.md")); err != nil {
		t.Fatalf("Claude scaffold not created: %v", err)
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
	repo := t.TempDir()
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

func TestSkillsRemoveAndUndoAcrossAgentGlobalSets(t *testing.T) {
	haloHome := t.TempDir()
	userHome := t.TempDir()
	t.Setenv("HALO_HOME", haloHome)
	t.Setenv("HOME", userHome)

	lib := libraryDir(haloHome)
	skillDir := filepath.Join(lib, "shared")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(skillDir, "SKILL.md"), []byte("# Shared\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, kind := range agents.All() {
		spec, _ := agents.Get(kind)
		if err := skills.SaveGlobal(agentGlobalPath(haloHome, spec), []string{"shared"}); err != nil {
			t.Fatal(err)
		}
	}

	if err := (&SkillsRemoveRunCmd{Names: []string{"shared"}, Force: true}).Run(); err != nil {
		t.Fatal(err)
	}
	for _, kind := range agents.All() {
		spec, _ := agents.Get(kind)
		got, err := skills.LoadGlobal(agentGlobalPath(haloHome, spec))
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 0 {
			t.Fatalf("%s global after remove = %v, want empty", kind, got)
		}
	}
	last, err := skills.LoadLastOp(lastOpPath(haloHome))
	if err != nil {
		t.Fatal(err)
	}
	wantMemberships := map[string][]string{"claude": {"shared"}, "codex": {"shared"}, "kimi": {"shared"}}
	if last == nil || !reflect.DeepEqual(last.WasGlobalByAgent, wantMemberships) {
		t.Fatalf("last op memberships = %+v, want %v", last, wantMemberships)
	}

	if err := (SkillsRemoveUndoCmd{}).Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(lib, "shared", "SKILL.md")); err != nil {
		t.Fatalf("skill not restored: %v", err)
	}
	for _, kind := range agents.All() {
		spec, _ := agents.Get(kind)
		global, err := skills.LoadGlobal(agentGlobalPath(haloHome, spec))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(global, []string{"shared"}) {
			t.Fatalf("%s global after undo = %v, want [shared]", kind, global)
		}
		dir, err := globalSkillsDir(spec)
		if err != nil {
			t.Fatal(err)
		}
		if fi, err := os.Lstat(filepath.Join(dir, "shared")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("%s global symlink not restored: fi=%v err=%v", kind, fi, err)
		}
	}
}

func TestInjectCodexSkillsNoOpThenCleanup(t *testing.T) {
	repo := t.TempDir()
	haloHome := t.TempDir()
	storeDir := t.TempDir()
	spec, _ := agents.Get(agents.Codex)
	ctx := &repoContext{home: haloHome, repo: repo, entry: registry.Entry{Store: storeDir}}
	target := filepath.Join(storeDir, spec.ProjectSkills)

	if err := injectSkills(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(storeDir, ".agents")); !os.IsNotExist(err) {
		t.Fatalf("unused Codex skills should not create .agents: %v", err)
	}

	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	skillDir := filepath.Join(libraryDir(haloHome), "golang")
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	rules := `{"rules":[{"match":"go.mod","skills":["golang"]}]}`
	if err := os.WriteFile(agentRulesPath(haloHome, spec), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := injectSkills(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if fi, err := os.Lstat(filepath.Join(target, "golang")); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("selected Codex skill not projected: fi=%v err=%v", fi, err)
	}

	if err := os.Remove(agentRulesPath(haloHome, spec)); err != nil {
		t.Fatal(err)
	}
	if err := injectSkills(ctx, spec); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(filepath.Join(target, "golang")); !os.IsNotExist(err) {
		t.Fatalf("cleared Codex rules left stale skill: %v", err)
	}
}
