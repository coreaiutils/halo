package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/registry"
)

func TestMain(m *testing.M) {
	// A late UI callback must never fall back to the developer's Halo home
	// after a test restores its temporary HALO_HOME.
	if err := os.Setenv("HALO_HOME", os.DevNull); err != nil {
		panic(err)
	}
	os.Exit(m.Run())
}

func newTestService(t *testing.T) (*Service, string, string) {
	t.Helper()
	haloHome := t.TempDir()
	userHome := t.TempDir()
	t.Setenv("HALO_HOME", haloHome)
	return &Service{UserHome: userHome}, haloHome, userHome
}

func makeGitRepo(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(filepath.Join(dir, ".git", "info"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeSkill(t *testing.T, baseDir, dirName, frontmatterName string) string {
	t.Helper()
	skillDir := filepath.Join(baseDir, dirName)
	if err := os.MkdirAll(skillDir, 0o755); err != nil {
		t.Fatal(err)
	}
	content := "# Skill\n"
	if frontmatterName != "" {
		content = "---\nname: " + frontmatterName + "\n---\n# Skill\n"
	}
	p := filepath.Join(skillDir, "SKILL.md")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestInitAndListRepos(t *testing.T) {
	svc, _, _ := newTestService(t)

	repos, err := svc.ListRepos()
	if err != nil {
		t.Fatalf("ListRepos empty: %v", err)
	}
	if len(repos) != 0 {
		t.Fatalf("expected 0 repos, got %d", len(repos))
	}

	repoA := makeGitRepo(t, "alpha")
	summaryA, err := svc.InitRepo(repoA, "")
	if err != nil {
		t.Fatalf("InitRepo alpha: %v", err)
	}
	if summaryA.Name != "alpha" {
		t.Errorf("Name = %q, want alpha", summaryA.Name)
	}
	if !summaryA.StoreExists || !summaryA.HasCanonical {
		t.Errorf("unexpected store flags: %+v", summaryA)
	}
	if !slices.Equal(summaryA.Agents, []string{"codex"}) {
		t.Errorf("Agents = %v, want [codex]", summaryA.Agents)
	}
	if _, err := os.Stat(filepath.Join(repoA, ".git", "info", "exclude")); !os.IsNotExist(err) {
		t.Fatalf("unexpected Git exclusions after init: %v", err)
	}

	repoB := makeGitRepo(t, "beta")
	if _, err := svc.InitRepo(repoB, "claude"); err == nil {
		t.Fatal("accepted retired agent")
	}
	if _, err := svc.InitRepo(repoB, "all"); err != nil {
		t.Fatal(err)
	}
	summaryB2, err := svc.InitRepo(repoB, "codex")
	if err != nil {
		t.Fatalf("re-InitRepo beta: %v", err)
	}
	if !slices.Equal(summaryB2.Agents, []string{"codex"}) {
		t.Errorf("merged Agents = %v, want [codex]", summaryB2.Agents)
	}

	repos, err = svc.ListRepos()
	if err != nil {
		t.Fatalf("ListRepos: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(repos))
	}
}

func TestInitRepoOnlyMovesCanonicalGuidance(t *testing.T) {
	svc, _, _ := newTestService(t)
	repo := makeGitRepo(t, "both")
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("# Canonical\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "CLAUDE.md"), []byte("# Legacy\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	summary, err := svc.InitRepo(repo, "all")
	if err != nil {
		t.Fatalf("InitRepo: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(repo, "CLAUDE.md")); err != nil || string(b) != "# Legacy\n" {
		t.Fatal("changed unrelated file")
	}
	doc, err := svc.ReadGuidance(summary.ID)
	if err != nil {
		t.Fatalf("ReadGuidance: %v", err)
	}
	if doc.Content != "# Canonical\n" {
		t.Errorf("content = %q, want # Canonical", doc.Content)
	}
}

func TestInitRepoValidationErrors(t *testing.T) {
	svc, _, _ := newTestService(t)

	if _, err := svc.InitRepo("", "all"); err == nil {
		t.Error("expected error for empty path")
	}
	if _, err := svc.InitRepo(filepath.Join(t.TempDir(), "does-not-exist"), "all"); err == nil {
		t.Error("expected error for missing path")
	}
	filePath := filepath.Join(t.TempDir(), "file.txt")
	if err := os.WriteFile(filePath, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InitRepo(filePath, "all"); err == nil {
		t.Error("expected error for non-directory path")
	}
	repo := makeGitRepo(t, "bad-agent")
	if _, err := svc.InitRepo(repo, "unknown-agent"); err == nil {
		t.Error("expected error for invalid agent selection")
	}
}

func TestGuidanceReadSaveAndMissing(t *testing.T) {
	svc, _, _ := newTestService(t)
	repo := makeGitRepo(t, "guidance")
	summary, err := svc.InitRepo(repo, "all")
	if err != nil {
		t.Fatalf("InitRepo: %v", err)
	}

	doc, err := svc.ReadGuidance(summary.ID)
	if err != nil {
		t.Fatalf("ReadGuidance: %v", err)
	}
	if !doc.Exists || doc.Content != agents.CanonicalScaffold {
		t.Errorf("unexpected initial guidance: %+v", doc)
	}

	updated := "# Custom Project Instructions\n\nFollow Go idioms.\n"
	if err := svc.SaveGuidance(summary.ID, updated); err != nil {
		t.Fatalf("SaveGuidance: %v", err)
	}
	doc2, err := svc.ReadGuidance(summary.ID)
	if err != nil {
		t.Fatalf("ReadGuidance after save: %v", err)
	}
	if !doc2.Exists || doc2.Content != updated {
		t.Errorf("got content %q, want %q", doc2.Content, updated)
	}

	// Remove AGENTS.md and confirm ReadGuidance returns Exists=false without error.
	if err := os.Remove(doc2.Path); err != nil {
		t.Fatal(err)
	}
	doc3, err := svc.ReadGuidance(summary.ID)
	if err != nil {
		t.Fatalf("ReadGuidance when absent: %v", err)
	}
	if doc3.Exists || doc3.Content != "" {
		t.Errorf("expected Exists=false and empty content, got %+v", doc3)
	}

	// Unknown repo ID errors.
	if _, err := svc.ReadGuidance("missing-id"); err == nil {
		t.Error("expected error for unknown repo ID")
	}
	if err := svc.SaveGuidance("missing-id", "x"); err == nil {
		t.Error("expected error for unknown repo ID")
	}
}

func TestListStoreFiles(t *testing.T) {
	svc, _, _ := newTestService(t)
	repo := makeGitRepo(t, "storefiles")
	summary, err := svc.InitRepo(repo, "all")
	if err != nil {
		t.Fatalf("InitRepo: %v", err)
	}

	nested := filepath.Join(summary.Store, ".agents", "skills", "demo")
	if err := os.MkdirAll(nested, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "SKILL.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}

	entries, err := svc.ListStoreFiles(summary.ID)
	if err != nil {
		t.Fatalf("ListStoreFiles: %v", err)
	}
	var rels []string
	for _, e := range entries {
		rels = append(rels, e.RelPath)
	}
	want := []string{
		".agents",
		".agents/skills",
		".agents/skills/demo",
		".agents/skills/demo/SKILL.md",
		"AGENTS.md",
	}
	if !slices.Equal(rels, want) {
		t.Errorf("RelPaths = %v, want %v", rels, want)
	}

	// Missing store returns empty slice, not an error.
	if err := os.RemoveAll(summary.Store); err != nil {
		t.Fatal(err)
	}
	empty, err := svc.ListStoreFiles(summary.ID)
	if err != nil {
		t.Fatalf("ListStoreFiles missing store: %v", err)
	}
	if len(empty) != 0 {
		t.Errorf("expected 0 entries, got %d", len(empty))
	}
}

func TestDoctorNativeContext(t *testing.T) {
	svc, _, home := newTestService(t)
	repo := makeGitRepo(t, "native")
	if _, err := svc.InitRepo(repo, "codex"); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", home)
	if err := os.WriteFile(filepath.Join(home, "codex"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if report, err := svc.Doctor(); err != nil || !report.Healthy {
		t.Fatalf("expected healthy native context: %+v %v", report, err)
	}
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if report, err := svc.Doctor(); err != nil || report.Healthy || !strings.Contains(report.Repos[0].NativeError, "AGENTS.md") {
		t.Fatalf("expected a reserved root path warning: %+v %v", report, err)
	}
}

func TestDoctor(t *testing.T) {
	svc, haloHome, userHome := newTestService(t)

	// One healthy repo, one repo with missing store.
	repoOK := makeGitRepo(t, "ok-repo")
	if _, err := svc.InitRepo(repoOK, "all"); err != nil {
		t.Fatalf("InitRepo ok: %v", err)
	}
	repoBroken := makeGitRepo(t, "broken-repo")
	brokenSummary, err := svc.InitRepo(repoBroken, "codex")
	if err != nil {
		t.Fatalf("InitRepo broken: %v", err)
	}
	if err := os.RemoveAll(brokenSummary.Store); err != nil {
		t.Fatal(err)
	}

	// Configure a missing global skill and a missing skill in Codex rules.
	writeSkill(t, filepath.Join(userHome, ".agents", "skills"), "real-skill", "real-skill")
	if err := os.WriteFile(
		filepath.Join(haloHome, "skills-global-codex.json"),
		[]byte(`{"skills":["real-skill","ghost-skill"]}`),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(haloHome, "skills-rules-codex.json"),
		[]byte(`{"hide":"off","rules":[{"match":"go.mod","skills":["missing-codex"]}]}`),
		0o644,
	); err != nil {
		t.Fatal(err)
	}

	report, err := svc.Doctor()
	if err != nil {
		t.Fatalf("Doctor: %v", err)
	}
	if report.Healthy {
		t.Errorf("expected DoctorReport.Healthy=false when store missing and skill issues exist")
	}
	if len(report.Agents) != 1 {
		t.Errorf("expected one agent check, got %d", len(report.Agents))
	}
	if len(report.Repos) != 2 {
		t.Fatalf("expected 2 repos in DoctorReport, got %d", len(report.Repos))
	}

	var foundBroken bool
	for _, r := range report.Repos {
		if r.ID == brokenSummary.ID {
			foundBroken = true
			if r.StoreExists || r.Healthy {
				t.Errorf("expected broken repo unhealthy, got %+v", r)
			}
		}
	}
	if !foundBroken {
		t.Error("broken repo not present in DoctorReport")
	}

	joinedIssues := strings.Join(report.SkillIssues, "\n")
	for _, want := range []string{"ghost-skill", "missing-codex"} {
		if !strings.Contains(joinedIssues, want) {
			t.Errorf("SkillIssues missing %q:\n%s", want, joinedIssues)
		}
	}
}

func TestListSkillsAndSetGlobalSkill(t *testing.T) {
	svc, haloHome, userHome := newTestService(t)

	// Install skills for Codex.
	writeSkill(t, filepath.Join(userHome, ".agents", "skills"), "go-dir", "golang-skill")
	writeSkill(t, filepath.Join(userHome, ".agents", "skills"), "rust-skill", "")
	writeSkill(t, filepath.Join(userHome, ".codex", "skills"), "codex-go", "codex-go")

	// Create a Go repo and register it.
	repo := makeGitRepo(t, "gorepo")
	if err := os.WriteFile(filepath.Join(repo, "go.mod"), []byte("module example.com/test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.InitRepo(repo, "all"); err != nil {
		t.Fatalf("InitRepo: %v", err)
	}

	// Without rules, all skills are visible.
	reports, err := svc.ListSkills(repo)
	if err != nil {
		t.Fatalf("ListSkills no rules: %v", err)
	}
	if len(reports) != 1 {
		t.Fatalf("expected one agent report, got %d", len(reports))
	}
	if reports[0].Agent != "codex" || reports[0].HasRules {
		t.Errorf("unexpected codex report without rules: %+v", reports[0])
	}
	for _, sk := range reports[0].Skills {
		if !sk.Visible || !sk.Installed {
			t.Errorf("expected skill visible & installed: %+v", sk)
		}
	}

	// Enable rust-skill globally for codex.
	if err := svc.SetGlobalSkill("codex", "rust-skill", true); err != nil {
		t.Fatalf("SetGlobalSkill enable: %v", err)
	}
	// Idempotent enable.
	if err := svc.SetGlobalSkill("codex", "rust-skill", true); err != nil {
		t.Fatalf("SetGlobalSkill idempotent enable: %v", err)
	}
	// Reject enabling nonexistent skill.
	if err := svc.SetGlobalSkill("codex", "nonexistent", true); err == nil {
		t.Error("expected error enabling nonexistent skill")
	}

	// Configure Codex rules matching go.mod -> golang-skill + missing-rule-skill.
	rulesJSON := `{
		"hide": "off",
		"rules": [
			{"match": "go.mod", "skills": ["golang-skill", "missing-rule-skill"]}
		]
	}`
	if err := os.WriteFile(filepath.Join(haloHome, "skills-rules-codex.json"), []byte(rulesJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	reports, err = svc.ListSkills(repo)
	if err != nil {
		t.Fatalf("ListSkills with rules: %v", err)
	}
	codexRep := reports[0]
	if !codexRep.HasRules || codexRep.HideMode != "off" || !codexRep.RepoEvaluated {
		t.Fatalf("unexpected codex report: %+v", codexRep)
	}
	if codexRep.HiddenCount != 1 {
		t.Errorf("HiddenCount = %d, want 1 (only codex-go is hidden)", codexRep.HiddenCount)
	}

	byName := map[string]SkillItem{}
	for _, sk := range codexRep.Skills {
		byName[sk.Name] = sk
	}
	if !byName["golang-skill"].Visible || byName["golang-skill"].MatchedBy != "go.mod" {
		t.Errorf("unexpected golang-skill: %+v", byName["golang-skill"])
	}
	if !byName["rust-skill"].Visible || !byName["rust-skill"].Global {
		t.Errorf("unexpected rust-skill: %+v", byName["rust-skill"])
	}
	if byName["missing-rule-skill"].Installed || byName["missing-rule-skill"].MatchedBy != "go.mod" {
		t.Errorf("unexpected missing-rule-skill: %+v", byName["missing-rule-skill"])
	}

	// Disable rust-skill globally -> now hiddenCount becomes 2.
	if err := svc.SetGlobalSkill("codex", "rust-skill", false); err != nil {
		t.Fatalf("SetGlobalSkill disable: %v", err)
	}
	reports, err = svc.ListSkills(repo)
	if err != nil {
		t.Fatalf("ListSkills after disable: %v", err)
	}
	if reports[0].HiddenCount != 2 {
		t.Errorf("HiddenCount = %d, want 2", reports[0].HiddenCount)
	}

	// Invalid inputs to SetGlobalSkill.
	if err := svc.SetGlobalSkill("invalid", "rust-skill", true); err == nil {
		t.Error("expected error for invalid agent")
	}
	if err := svc.SetGlobalSkill("codex", "", true); err == nil {
		t.Error("expected error for empty skill name")
	}

	// Verify registry entry with legacy empty Agents still works in ListRepos.
	if err := registry.Update(func(reg *registry.Registry) error {
		for id, e := range reg.Entries {
			e.Agents = nil
			reg.Put(e)
			_ = id
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	listed, err := svc.ListRepos()
	if err != nil {
		t.Fatalf("ListRepos legacy empty agents: %v", err)
	}
	if len(listed) != 1 || !slices.Equal(listed[0].Agents, []string{"codex"}) {
		t.Errorf("legacy empty agents should default to [codex], got %+v", listed)
	}
}

func TestConcurrentGlobalSkillToggles(t *testing.T) {
	svc, _, userHome := newTestService(t)
	const count = 20
	for i := range count {
		writeSkill(t, filepath.Join(userHome, ".agents", "skills"), fmt.Sprintf("s%d", i), "")
	}
	var wg sync.WaitGroup
	for i := range count {
		wg.Go(func() {
			if err := svc.SetGlobalSkill("codex", fmt.Sprintf("s%d", i), true); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	reports, err := svc.ListSkills("")
	if err != nil {
		t.Fatal(err)
	}
	if got := len(reports[0].GlobalSkills); got != count {
		t.Fatalf("kept %d of %d global skills", got, count)
	}
}
