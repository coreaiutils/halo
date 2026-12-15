package desktop

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/mount"
	"github.com/alexrios/halo/internal/registry"
)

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
	if !summaryA.StoreExists || !summaryA.HasCanonical || summaryA.HasLegacyClaude {
		t.Errorf("unexpected store flags: %+v", summaryA)
	}
	if !slices.Equal(summaryA.Agents, []string{"claude", "codex"}) {
		t.Errorf("Agents = %v, want [claude codex]", summaryA.Agents)
	}
	if summaryA.Mounted {
		t.Errorf("expected unmounted")
	}

	excludeData, err := os.ReadFile(filepath.Join(repoA, ".git", "info", "exclude"))
	if err != nil {
		t.Fatalf("read git exclude: %v", err)
	}
	for _, want := range []string{"AGENTS.md", "CLAUDE.md", ".agents", ".claude"} {
		if !strings.Contains(string(excludeData), want) {
			t.Errorf(".git/info/exclude missing %q:\n%s", want, excludeData)
		}
	}

	// Repo with lone CLAUDE.md should be promoted to AGENTS.md.
	repoB := makeGitRepo(t, "beta")
	if err := os.WriteFile(filepath.Join(repoB, "CLAUDE.md"), []byte("# From Claude\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	summaryB, err := svc.InitRepo(repoB, "claude")
	if err != nil {
		t.Fatalf("InitRepo beta: %v", err)
	}
	if !summaryB.HasCanonical || summaryB.HasLegacyClaude {
		t.Errorf("expected CLAUDE.md promoted to AGENTS.md, got %+v", summaryB)
	}
	if !slices.Equal(summaryB.Agents, []string{"claude"}) {
		t.Errorf("Agents = %v, want [claude]", summaryB.Agents)
	}
	if _, err := os.Lstat(filepath.Join(repoB, "CLAUDE.md")); !os.IsNotExist(err) {
		t.Errorf("CLAUDE.md should have been moved out of repo")
	}
	docB, err := svc.ReadGuidance(summaryB.ID)
	if err != nil {
		t.Fatalf("ReadGuidance beta: %v", err)
	}
	if docB.Content != "# From Claude\n" {
		t.Errorf("promoted content = %q, want %q", docB.Content, "# From Claude\n")
	}

	// Re-init beta with codex should merge agents to [claude, codex].
	summaryB2, err := svc.InitRepo(repoB, "codex")
	if err != nil {
		t.Fatalf("re-InitRepo beta: %v", err)
	}
	if !slices.Equal(summaryB2.Agents, []string{"claude", "codex"}) {
		t.Errorf("merged Agents = %v, want [claude codex]", summaryB2.Agents)
	}

	repos, err = svc.ListRepos()
	if err != nil {
		t.Fatalf("ListRepos: %v", err)
	}
	if len(repos) != 2 {
		t.Fatalf("expected 2 repos, got %d", len(repos))
	}
}

func TestInitRepoKeepsBothWhenAgentsAndClaudeExist(t *testing.T) {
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
	if !summary.HasCanonical || !summary.HasLegacyClaude {
		t.Errorf("expected both HasCanonical and HasLegacyClaude, got %+v", summary)
	}
	doc, err := svc.ReadGuidance(summary.ID)
	if err != nil {
		t.Fatalf("ReadGuidance: %v", err)
	}
	if !doc.HasLegacyClaude || doc.LegacyPath == "" {
		t.Errorf("expected legacy CLAUDE.md reported, got %+v", doc)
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

func TestMountAndUmountRepo(t *testing.T) {
	svc, _, _ := newTestService(t)
	repo := makeGitRepo(t, "mntrepo")
	summary, err := svc.InitRepo(repo, "all")
	if err != nil {
		t.Fatalf("InitRepo: %v", err)
	}

	// Unmounting an unmounted repo is a no-op.
	if err := svc.UmountRepo(summary.ID); err != nil {
		t.Fatalf("UmountRepo on idle repo: %v", err)
	}
	if err := svc.UmountRepo("no-such-id"); err == nil {
		t.Error("expected error for unknown repo ID")
	}
	if err := svc.MountRepo("no-such-id"); err == nil {
		t.Error("expected error for unknown repo ID")
	}

	if mount.EngineAvailable() != nil {
		t.Skip("FUSE engine not available in test environment")
	}

	// Fake halo binary signaling ok on fd 3.
	binDir := t.TempDir()
	okBin := filepath.Join(binDir, "halo-ok")
	if err := os.WriteFile(okBin, []byte("#!/bin/sh\necho ok >&3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	svc.HaloBin = okBin
	if err := svc.MountRepo(summary.ID); err != nil {
		t.Fatalf("MountRepo ok handshake: %v", err)
	}

	// Fake halo binary signaling err on fd 3.
	errBin := filepath.Join(binDir, "halo-err")
	if err := os.WriteFile(errBin, []byte("#!/bin/sh\necho 'err: simulated failure' >&3\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	svc.HaloBin = errBin
	err = svc.MountRepo(summary.ID)
	if err == nil || !strings.Contains(err.Error(), "simulated failure") {
		t.Fatalf("expected simulated failure error, got: %v", err)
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
	brokenSummary, err := svc.InitRepo(repoBroken, "claude")
	if err != nil {
		t.Fatalf("InitRepo broken: %v", err)
	}
	if err := os.RemoveAll(brokenSummary.Store); err != nil {
		t.Fatal(err)
	}

	// Configure a missing global skill and invalid codex hide mode.
	writeSkill(t, filepath.Join(userHome, ".claude", "skills"), "real-skill", "real-skill")
	if err := os.WriteFile(
		filepath.Join(haloHome, "skills-global.json"),
		[]byte(`{"skills":["real-skill","ghost-skill"]}`),
		0o644,
	); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(
		filepath.Join(haloHome, "skills-rules-codex.json"),
		[]byte(`{"hide":"name-only","rules":[{"match":"go.mod","skills":["missing-codex"]}]}`),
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
	if len(report.Agents) != 2 {
		t.Errorf("expected 2 agent checks, got %d", len(report.Agents))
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
	for _, want := range []string{"ghost-skill", "codex only supports hide", "missing-codex"} {
		if !strings.Contains(joinedIssues, want) {
			t.Errorf("SkillIssues missing %q:\n%s", want, joinedIssues)
		}
	}
}

func TestListSkillsAndSetGlobalSkill(t *testing.T) {
	svc, haloHome, userHome := newTestService(t)

	// Install skills for Claude and Codex.
	writeSkill(t, filepath.Join(userHome, ".claude", "skills"), "go-dir", "golang-skill")
	writeSkill(t, filepath.Join(userHome, ".claude", "skills"), "rust-skill", "")
	writeSkill(t, filepath.Join(userHome, ".agents", "skills"), "codex-go", "codex-go")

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
	if len(reports) != 2 {
		t.Fatalf("expected 2 agent reports, got %d", len(reports))
	}
	if reports[0].Agent != "claude" || reports[0].HasRules {
		t.Errorf("unexpected claude report without rules: %+v", reports[0])
	}
	for _, sk := range reports[0].Skills {
		if !sk.Visible || !sk.Installed {
			t.Errorf("expected skill visible & installed: %+v", sk)
		}
	}

	// Enable rust-skill globally for claude.
	if err := svc.SetGlobalSkill("claude", "rust-skill", true); err != nil {
		t.Fatalf("SetGlobalSkill enable: %v", err)
	}
	// Idempotent enable.
	if err := svc.SetGlobalSkill("claude", "rust-skill", true); err != nil {
		t.Fatalf("SetGlobalSkill idempotent enable: %v", err)
	}
	// Reject enabling nonexistent skill.
	if err := svc.SetGlobalSkill("claude", "nonexistent", true); err == nil {
		t.Error("expected error enabling nonexistent skill")
	}

	// Configure Claude rules matching go.mod -> golang-skill + missing-rule-skill.
	rulesJSON := `{
		"hide": "name-only",
		"rules": [
			{"match": "go.mod", "skills": ["golang-skill", "missing-rule-skill"]}
		]
	}`
	if err := os.WriteFile(filepath.Join(haloHome, "skills-rules.json"), []byte(rulesJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	reports, err = svc.ListSkills(repo)
	if err != nil {
		t.Fatalf("ListSkills with rules: %v", err)
	}
	claudeRep := reports[0]
	if !claudeRep.HasRules || claudeRep.HideMode != "name-only" || !claudeRep.RepoEvaluated {
		t.Fatalf("unexpected claude report: %+v", claudeRep)
	}
	if claudeRep.HiddenCount != 0 {
		t.Errorf("HiddenCount = %d, want 0 (rust-skill is global, golang-skill matched)", claudeRep.HiddenCount)
	}

	byName := map[string]SkillItem{}
	for _, sk := range claudeRep.Skills {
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

	// Disable rust-skill globally -> now hiddenCount becomes 1.
	if err := svc.SetGlobalSkill("claude", "rust-skill", false); err != nil {
		t.Fatalf("SetGlobalSkill disable: %v", err)
	}
	reports, err = svc.ListSkills(repo)
	if err != nil {
		t.Fatalf("ListSkills after disable: %v", err)
	}
	if reports[0].HiddenCount != 1 {
		t.Errorf("HiddenCount = %d, want 1", reports[0].HiddenCount)
	}

	// Invalid inputs to SetGlobalSkill.
	if err := svc.SetGlobalSkill("invalid", "rust-skill", true); err == nil {
		t.Error("expected error for invalid agent")
	}
	if err := svc.SetGlobalSkill("claude", "", true); err == nil {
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
	if len(listed) != 1 || !slices.Equal(listed[0].Agents, []string{"claude"}) {
		t.Errorf("legacy empty agents should default to [claude], got %+v", listed)
	}
}
