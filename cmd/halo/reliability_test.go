package main

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/skills"
)

func TestSkillFlagsCoverDuplicates(t *testing.T) {
	repo, haloHome, userHome := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", userHome)
	ctx := &repoContext{home: haloHome, repo: repo}
	codex, _ := agents.Get(agents.Codex)
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	rules := `{"rules":[{"match":"go.mod","skills":["shown","linked"]}]}`
	if err := os.WriteFile(agentRulesPath(haloHome, codex), []byte(rules), 0o644); err != nil {
		t.Fatal(err)
	}

	hidden := installSkill(t, userHome, ".agents/skills", "hidden")
	linked := installSkill(t, userHome, ".agents/skills", "linked")
	shown := installSkill(t, userHome, ".agents/skills", "shown")
	hiddenCopy := installSkill(t, userHome, ".codex/skills", "hidden")
	shownCopy := installSkill(t, userHome, ".codex/skills", "shown")
	// Codex resolves links, so an entry for this alias would override the original.
	if err := os.Symlink(filepath.Dir(linked), filepath.Join(userHome, ".codex/skills/linked")); err != nil {
		t.Fatal(err)
	}

	got, err := skillFlags(ctx, codex)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(path string, enabled bool) string {
		return fmt.Sprintf("{path=%q,enabled=%t}", path, enabled)
	}
	want := []string{"-c", "skills.config=[" + strings.Join([]string{
		entry(linked, true), entry(shown, true), entry(shownCopy, false),
		entry(hidden, false), entry(hiddenCopy, false),
	}, ",") + "]"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("skillFlags =\n%v\nwant\n%v", got, want)
	}
}

func TestConcurrentGlobalSkillAdds(t *testing.T) {
	haloHome, userHome := t.TempDir(), t.TempDir()
	t.Setenv("HOME", userHome)
	t.Setenv("HALO_HOME", haloHome)
	var want []string
	for i := range 20 {
		name := fmt.Sprintf("s%02d", i)
		installSkill(t, userHome, ".agents/skills", name)
		want = append(want, name)
	}
	var wg sync.WaitGroup
	for _, name := range want {
		wg.Go(func() {
			if err := (&SkillsGlobalAddCmd{Names: []string{name}, Agent: "codex"}).Run(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	codex, _ := agents.Get(agents.Codex)
	got, err := skills.LoadGlobal(agentGlobalPath(haloHome, codex))
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("lost updates: got %v", got)
	}
}

func TestDoctorReportsFailure(t *testing.T) {
	repo, home := repoDir(t), t.TempDir()
	t.Chdir(repo)
	t.Setenv("HOME", home)
	t.Setenv("HALO_HOME", filepath.Join(home, ".halo"))
	if err := (&InitCmd{}).Run(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", home)
	if err := (DoctorCmd{}).Run(); err == nil {
		t.Fatal("succeeded without Codex")
	}
	t.Setenv("PATH", home+":/bin:/usr/bin")
	const script = `#!/bin/sh
mkdir "$5/v2"
echo '{}' > "$5/v2/ThreadInjectItemsParams.json"
echo '{"properties":{"selectedCapabilityRoots":{}}}' > "$5/v2/ThreadStartParams.json"
`
	if err := os.WriteFile(filepath.Join(home, "codex"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := (DoctorCmd{}).Run(); err != nil {
		t.Fatalf("healthy setup: %v", err)
	}

	codex, _ := agents.Get(agents.Codex)
	global := agentGlobalPath(filepath.Join(home, ".halo"), codex)
	if err := skills.SaveGlobal(global, []string{"missing"}); err != nil {
		t.Fatal(err)
	}
	if err := (DoctorCmd{}).Run(); err == nil {
		t.Error("succeeded with a missing skill")
	}
	if err := os.Remove(global); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile("AGENTS.md", nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := (DoctorCmd{}).Run(); err == nil {
		t.Error("succeeded with a blocked repository")
	}
	if err := os.Remove("AGENTS.md"); err != nil {
		t.Fatal(err)
	}
	ctx, err := load()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(ctx.entry.Store); err != nil {
		t.Fatal(err)
	}
	if err := (DoctorCmd{}).Run(); err == nil {
		t.Error("succeeded with a missing store")
	}
}

func TestEditAcceptsEditorArguments(t *testing.T) {
	repo, home := repoDir(t), t.TempDir()
	t.Chdir(repo)
	t.Setenv("HALO_HOME", filepath.Join(home, "halo home"))
	if err := (&InitCmd{}).Run(); err != nil {
		t.Fatal(err)
	}
	ctx, err := load()
	if err != nil {
		t.Fatal(err)
	}
	editor, out := filepath.Join(home, "my editor"), filepath.Join(home, "out")
	script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > '" + out + "'\n"
	if err := os.WriteFile(editor, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	for value, want := range map[string]string{
		editor:                                ctx.entry.Store + "\n",
		"'" + editor + "' --wait 'two words'": "--wait\ntwo words\n" + ctx.entry.Store + "\n",
	} {
		t.Setenv("EDITOR", value)
		if err := (EditCmd{}).Run(); err != nil {
			t.Fatalf("EDITOR=%q: %v", value, err)
		}
		got, err := os.ReadFile(out)
		if err != nil || string(got) != want {
			t.Errorf("EDITOR=%q: arguments %q, want %q (%v)", value, got, want, err)
		}
	}
}
