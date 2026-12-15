package desktop

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func setupPopulatedUI(t *testing.T) (*Service, *App, RepoSummary, RepoSummary) {
	t.Helper()
	svc, _, userHome := newTestService(t)

	// Install realistic global skills for Claude and Codex.
	writeSkill(t, filepath.Join(userHome, ".claude", "skills"), "go-testing", "go-testing")
	writeSkill(t, filepath.Join(userHome, ".claude", "skills"), "code-review", "code-review")
	writeSkill(t, filepath.Join(userHome, ".codex", "skills"), "sql-safety", "sql-safety")
	if err := svc.SetGlobalSkill("claude", "go-testing", true); err != nil {
		t.Fatalf("SetGlobalSkill: %v", err)
	}

	repo1Dir := makeGitRepo(t, "halo-core")
	repo2Dir := makeGitRepo(t, "billing-service")

	r1, err := svc.InitRepo(repo1Dir, "all")
	if err != nil {
		t.Fatalf("InitRepo repo1: %v", err)
	}
	r2, err := svc.InitRepo(repo2Dir, "claude")
	if err != nil {
		t.Fatalf("InitRepo repo2: %v", err)
	}

	if err := svc.SaveGuidance(r1.ID, "# Halo Core — AGENTS.md\n\n## Build & Test\n- Run `go test -race ./...` before committing.\n- Keep FUSE mount code free of CGO.\n\n## Architecture\n- `internal/registry`: locked JSON repo registry\n- `internal/mount`: union FUSE overlay & projection\n- `internal/desktop`: native desktop service and UI\n"); err != nil {
		t.Fatalf("SaveGuidance r1: %v", err)
	}
	if err := svc.SaveGuidance(r2.ID, "# Billing Service — AGENTS.md\n\n- All ledger mutations must be idempotent.\n- Use integer minor units for currency amounts.\n"); err != nil {
		t.Fatalf("SaveGuidance r2: %v", err)
	}

	app := NewApp(svc)
	if err := app.LoadSync(); err != nil {
		t.Fatalf("LoadSync: %v", err)
	}
	return svc, app, r1, r2
}

func waitUntil(t *testing.T, tt *ui.Tester, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		tt.Frame()
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	tt.Frame()
	if !cond() {
		t.Fatalf("condition not met within %v", timeout)
	}
}

func assertNoUntracked(t *testing.T, tt *ui.Tester) {
	t.Helper()
	if u := tt.Untracked(); len(u) > 0 {
		t.Fatalf("expected no untracked signal reads, got: %v", u)
	}
}

func TestUINavigationAndNoUntrackedReads(t *testing.T) {
	_, app, _, _ := setupPopulatedUI(t)

	tt := ui.NewTester(app.View, 1100, 720)
	defer tt.Close()

	if !tt.HasText("Repositories") {
		t.Fatalf("expected Repositories view on startup; texts=%v", tt.Texts())
	}
	if !tt.HasText("halo-core") || !tt.HasText("billing-service") {
		t.Fatalf("expected both repos in list; texts=%v", tt.Texts())
	}

	// Navigate to Skills.
	if err := tt.Click("Skills"); err != nil {
		t.Fatalf("click Skills: %v", err)
	}
	if !tt.HasText("Refresh Skills") {
		t.Fatalf("expected Skills view header; texts=%v", tt.Texts())
	}
	if !tt.HasText("go-testing") || !tt.HasText("sql-safety") {
		t.Fatalf("expected discovered skills in Skills view; texts=%v", tt.Texts())
	}

	// Navigate to Doctor.
	if err := tt.Click("Doctor"); err != nil {
		t.Fatalf("click Doctor: %v", err)
	}
	if !tt.HasText("FUSE Mount Engine") {
		t.Fatalf("expected FUSE Mount Engine in Doctor view; texts=%v", tt.Texts())
	}
	if !tt.HasText("Re-check") {
		t.Fatalf("expected Re-check button in Doctor view")
	}

	// Navigate back to Repositories.
	if err := tt.Click("Repositories"); err != nil {
		t.Fatalf("click Repositories: %v", err)
	}
	if !tt.HasText("Overview") {
		t.Fatalf("expected Overview tab in Repositories view")
	}

	assertNoUntracked(t, tt)
}

func TestUIRepoSelectionAndTabs(t *testing.T) {
	_, app, r1, r2 := setupPopulatedUI(t)

	tt := ui.NewTester(app.View, 1100, 720)
	defer tt.Close()

	// Select r2 by clicking its row label.
	if err := tt.Click("billing-service"); err != nil {
		t.Fatalf("click billing-service: %v", err)
	}
	waitUntil(t, tt, 2*time.Second, func() bool {
		return app.selectedRepoID.Peek() == r2.ID && strings.Contains(app.guidanceSaved.Peek(), "Billing Service")
	})

	// Switch across Overview -> AGENTS.md -> Store -> Skills tabs.
	if err := tt.Click("AGENTS.md"); err != nil {
		t.Fatalf("click AGENTS.md tab: %v", err)
	}
	if app.repoTab.Peek() != 1 {
		t.Fatalf("expected repoTab=1, got %d", app.repoTab.Peek())
	}

	if err := tt.Click("Store"); err != nil {
		t.Fatalf("click Store tab: %v", err)
	}
	if !tt.HasText("AGENTS.md") {
		t.Fatalf("expected AGENTS.md entry in Store tab; texts=%v", tt.Texts())
	}

	// Switch back to r1.
	if err := tt.Click("halo-core"); err != nil {
		t.Fatalf("click halo-core: %v", err)
	}
	waitUntil(t, tt, 2*time.Second, func() bool {
		return app.selectedRepoID.Peek() == r1.ID && strings.Contains(app.guidanceSaved.Peek(), "Halo Core")
	})

	assertNoUntracked(t, tt)
}

func TestUIGuidanceEditAndSave(t *testing.T) {
	svc, app, r1, _ := setupPopulatedUI(t)
	app.selectedRepoID.Set(r1.ID)
	app.repoTab.Set(1) // AGENTS.md tab
	if err := app.LoadSync(); err != nil {
		t.Fatalf("LoadSync: %v", err)
	}

	tt := ui.NewTester(app.View, 1100, 720)
	defer tt.Close()

	// Edit the draft signal (simulating user editing in TextArea).
	updated := "# Halo Core — AGENTS.md\n\nUpdated via desktop UI test.\n"
	app.guidanceDraft.Set(updated)
	tt.Frame()

	if !app.guidanceDirty.Get() {
		t.Fatalf("expected guidanceDirty=true after editing")
	}

	if err := tt.Click("Save"); err != nil {
		t.Fatalf("click Save: %v", err)
	}

	waitUntil(t, tt, 2*time.Second, func() bool {
		return !app.savingGuidance.Peek() && !app.guidanceDirty.Get()
	})

	doc, err := svc.ReadGuidance(r1.ID)
	if err != nil {
		t.Fatalf("ReadGuidance: %v", err)
	}
	if doc.Content != updated {
		t.Fatalf("saved content mismatch:\ngot:  %q\nwant: %q", doc.Content, updated)
	}

	assertNoUntracked(t, tt)
}

func TestUIThemeSwitching(t *testing.T) {
	_, app, _, _ := setupPopulatedUI(t)

	tt := ui.NewTester(app.View, 1100, 720)
	defer tt.Close()

	if err := tt.Click("Light"); err != nil {
		t.Fatalf("click Light: %v", err)
	}
	if app.themeIdx.Peek() != 1 {
		t.Fatalf("themeIdx = %d, want 1", app.themeIdx.Peek())
	}

	if err := tt.Click("Dark"); err != nil {
		t.Fatalf("click Dark: %v", err)
	}
	if app.themeIdx.Peek() != 2 {
		t.Fatalf("themeIdx = %d, want 2", app.themeIdx.Peek())
	}

	if err := tt.Click("System"); err != nil {
		t.Fatalf("click System: %v", err)
	}
	if app.themeIdx.Peek() != 0 {
		t.Fatalf("themeIdx = %d, want 0", app.themeIdx.Peek())
	}

	assertNoUntracked(t, tt)
}

func TestUIRenderScreenshots(t *testing.T) {
	_, app, r1, _ := setupPopulatedUI(t)
	app.selectedRepoID.Set(r1.ID)
	app.repoTab.Set(1) // AGENTS.md editor visible alongside repo list and sidebar
	if err := app.LoadSync(); err != nil {
		t.Fatalf("LoadSync: %v", err)
	}

	outDir := os.Getenv("HALO_SCREENSHOT_DIR")
	if outDir == "" {
		outDir = t.TempDir()
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir screenshot dir: %v", err)
	}

	cases := []struct {
		name     string
		themeIdx int
		dark     bool
		file     string
	}{
		{name: "light", themeIdx: 1, dark: false, file: "halo-ui-light.png"},
		{name: "dark", themeIdx: 2, dark: true, file: "halo-ui-dark.png"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			app.themeIdx.Set(tc.themeIdx)
			tt := ui.NewTester(app.View, 1100, 720)
			defer tt.Close()
			tt.SetDark(tc.dark)
			tt.Frame()

			img := tt.Image()
			if img == nil {
				t.Fatalf("Tester.Image returned nil")
			}
			bounds := img.Bounds()
			if bounds.Dx() != 1100 || bounds.Dy() != 720 {
				t.Fatalf("screenshot bounds = %dx%d, want 1100x720", bounds.Dx(), bounds.Dy())
			}

			outPath := filepath.Join(outDir, tc.file)
			f, err := os.Create(outPath)
			if err != nil {
				t.Fatalf("create %s: %v", outPath, err)
			}
			if err := png.Encode(f, img); err != nil {
				f.Close()
				t.Fatalf("encode png %s: %v", outPath, err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("close %s: %v", outPath, err)
			}

			assertNoUntracked(t, tt)
		})
	}
}

// tabUntil presses Tab (or Shift+Tab if reverse is true) up to maxSteps times
// until the control with label has focus. Never uses pointer/Click.
func tabUntil(t *testing.T, tt *ui.Tester, label string, maxSteps int, reverse bool) {
	t.Helper()
	var mods ui.Modifiers
	if reverse {
		mods = ui.Shift
	}
	for range maxSteps {
		if tt.Focused(label) {
			return
		}
		tt.Key(mods, ui.KeyTab)
		tt.Frame()
		if tt.Focused(label) {
			return
		}
	}
	t.Fatalf("failed to reach focus on %q within %d Tab presses (reverse=%v)", label, maxSteps, reverse)
}

func TestUIKeyboardOnlyNavigationAndScrollViews(t *testing.T) {
	_, app, r1, r2 := setupPopulatedUI(t)

	tt := ui.NewTester(app.View, 1100, 720)
	defer tt.Close()
	tt.Frame()

	// 1. Tab into Sidebar ("Navigation") and verify focus.
	tabUntil(t, tt, "Navigation", 5, false)

	// 2. Tab to Theme segmented control ("System" segment) and cycle System -> Light -> Dark -> System via Arrow keys.
	tabUntil(t, tt, "System", 5, false)
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if app.themeIdx.Peek() != 1 || !tt.Focused("Light") {
		t.Fatalf("after ArrowRight on Theme, themeIdx=%d focusedLight=%v, want 1/true", app.themeIdx.Peek(), tt.Focused("Light"))
	}
	tt.Key(0, ui.KeyRight)
	tt.Frame()
	if app.themeIdx.Peek() != 2 || !tt.Focused("Dark") {
		t.Fatalf("after second ArrowRight on Theme, themeIdx=%d focusedDark=%v, want 2/true", app.themeIdx.Peek(), tt.Focused("Dark"))
	}
	tt.Key(0, ui.KeyLeft)
	tt.Key(0, ui.KeyLeft)
	tt.Frame()
	if app.themeIdx.Peek() != 0 || !tt.Focused("System") {
		t.Fatalf("after ArrowLeft x2 on Theme, themeIdx=%d focusedSystem=%v, want 0/true", app.themeIdx.Peek(), tt.Focused("System"))
	}

	// 3. Tab to Refresh button, activate via Enter, verify focus is restored after async refresh.
	tabUntil(t, tt, "Refresh", 5, false)
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, tt, 2*time.Second, func() bool {
		return !app.busy.Peek() && tt.Focused("Refresh")
	})

	// 4. Tab to Filter repositories SearchField, type filter query, then clear with Escape.
	tabUntil(t, tt, "Filter repositories", 5, false)
	tt.Type("billing")
	tt.Frame()
	if got := len(app.filteredRepos.Get()); got != 1 {
		t.Fatalf("expected 1 filtered repo for 'billing', got %d", got)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if got := len(app.filteredRepos.Get()); got != 2 {
		t.Fatalf("expected 2 repos after Escape clears SearchField, got %d", got)
	}

	// 5. Tab to Repositories List and select r2 via ArrowDown, then back to r1 via ArrowUp.
	tabUntil(t, tt, "Repositories", 5, false)
	tt.Key(0, ui.KeyDown)
	waitUntil(t, tt, 2*time.Second, func() bool {
		return app.selectedRepoID.Peek() == r2.ID && strings.Contains(app.guidanceSaved.Peek(), "Billing Service")
	})
	tt.Key(0, ui.KeyUp)
	waitUntil(t, tt, 2*time.Second, func() bool {
		return app.selectedRepoID.Peek() == r1.ID && strings.Contains(app.guidanceSaved.Peek(), "Halo Core")
	})

	// 6. Tab to Mount button, activate via Enter, verify focus stays on Mount/Unmount button after completion.
	// If FUSE mount succeeds in this environment, press Enter again to Unmount and verify focus stays on Mount.
	t.Cleanup(func() {
		_ = app.svc.UmountRepo(r1.ID)
	})
	tabUntil(t, tt, "Mount", 5, false)
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, tt, 2*time.Second, func() bool {
		return !app.mountBusy.Peek() && (tt.Focused("Mount") || tt.Focused("Unmount"))
	})
	if tt.Focused("Unmount") {
		tt.Key(0, ui.KeyEnter)
		waitUntil(t, tt, 2*time.Second, func() bool {
			return !app.mountBusy.Peek() && tt.Focused("Mount")
		})
	}

	// 7. Tab to Repository sections Tabs ("Overview" tab) and verify Overview ScrollView is keyboard-focusable.
	tabUntil(t, tt, "Overview", 5, false)
	tabUntil(t, tt, "Repository overview", 5, false)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyPageDown)
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	if !tt.Focused("Repository overview") {
		t.Fatalf("expected focus to remain on Repository overview ScrollView while scrolling")
	}

	// 8. Shift+Tab back to Tabs ("Overview"), ArrowRight x2 to Store tab, Tab to Store files ScrollView.
	tabUntil(t, tt, "Overview", 5, true)
	tt.Key(0, ui.KeyRight) // AGENTS.md
	tt.Key(0, ui.KeyRight) // Store
	tt.Frame()
	if app.repoTab.Peek() != 2 || !tt.Focused("Store") {
		t.Fatalf("expected repoTab=2 (Store) and Store tab focused, got tab=%d focused=%v", app.repoTab.Peek(), tt.Focused("Store"))
	}
	tabUntil(t, tt, "Store files", 5, false)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyHome)
	tt.Frame()
	if !tt.Focused("Store files") {
		t.Fatalf("expected focus to remain on Store files ScrollView while scrolling")
	}

	// 9. Navigate via Sidebar keyboard to Skills screen, activate Refresh Skills, and toggle a skill switch.
	tabUntil(t, tt, "Navigation", 15, true)
	tt.Key(0, ui.KeyDown) // Skills
	tt.Frame()
	if app.nav.Peek() != navSkills {
		t.Fatalf("expected nav=%q after ArrowDown in Sidebar, got %q", navSkills, app.nav.Peek())
	}

	tabUntil(t, tt, "Refresh Skills", 10, false)
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, tt, 2*time.Second, func() bool {
		return !app.skillsLoading.Peek() && tt.Focused("Refresh Skills")
	})

	const skillSwitchLabel = "Global claude skill go-testing"
	tabUntil(t, tt, skillSwitchLabel, 10, false)
	tt.Key(0, ui.KeySpace)
	waitUntil(t, tt, 2*time.Second, func() bool {
		return tt.Focused(skillSwitchLabel) && !tt.Checked(skillSwitchLabel)
	})

	// 10. Navigate via Sidebar keyboard to Doctor screen, activate Re-check, and focus Doctor diagnostics ScrollView.
	tabUntil(t, tt, "Navigation", 15, true)
	tt.Key(0, ui.KeyDown) // Doctor
	tt.Frame()
	if app.nav.Peek() != navDoctor {
		t.Fatalf("expected nav=%q after ArrowDown in Sidebar, got %q", navDoctor, app.nav.Peek())
	}

	tabUntil(t, tt, "Re-check", 10, false)
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, tt, 2*time.Second, func() bool {
		return !app.doctorLoading.Peek() && tt.Focused("Re-check")
	})

	tabUntil(t, tt, "Doctor diagnostics", 5, false)
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyPageDown)
	tt.Frame()
	if !tt.Focused("Doctor diagnostics") {
		t.Fatalf("expected focus to remain on Doctor diagnostics ScrollView while scrolling")
	}

	assertNoUntracked(t, tt)
}

func TestUIKeyboardOnlyGuidanceRevertSaveAndNoTabTrap(t *testing.T) {
	svc, app, r1, _ := setupPopulatedUI(t)
	app.selectedRepoID.Set(r1.ID)
	app.repoTab.Set(1) // AGENTS.md
	if err := app.LoadSync(); err != nil {
		t.Fatalf("LoadSync: %v", err)
	}

	tt := ui.NewTester(app.View, 1100, 720)
	defer tt.Close()
	tt.Frame()

	// Tab to the AGENTS.md TextArea.
	tabUntil(t, tt, "AGENTS.md editor", 15, false)

	// Verify Tab exits TextArea (no focus trap) and Shift+Tab returns to it.
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if tt.Focused("AGENTS.md editor") {
		t.Fatalf("Tab was trapped inside AGENTS.md TextArea")
	}
	tabUntil(t, tt, "AGENTS.md editor", 15, true)

	// Type into TextArea to dirty the document.
	original := app.guidanceSaved.Peek()
	tt.Type("Keyboard edit line\n")
	tt.Frame()
	if !app.guidanceDirty.Get() {
		t.Fatalf("expected guidanceDirty=true after typing in TextArea")
	}

	// Shift+Tab to Revert and press Enter -> draft reverts AND focus moves cleanly to AGENTS.md editor.
	tabUntil(t, tt, "Revert", 5, true)
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, tt, 2*time.Second, func() bool {
		return !app.guidanceDirty.Get() && tt.Focused("AGENTS.md editor")
	})
	if got := app.guidanceDraft.Peek(); got != original {
		t.Fatalf("draft not reverted: got %q, want %q", got, original)
	}

	// Type again, Shift+Tab to Save, press Enter -> saves to disk AND focus moves cleanly to AGENTS.md editor.
	tt.Type("Saved via keyboard\n")
	tt.Frame()
	if !app.guidanceDirty.Get() {
		t.Fatalf("expected guidanceDirty=true after second edit")
	}
	expectedSaved := app.guidanceDraft.Peek()

	tabUntil(t, tt, "Save", 5, true)
	tt.Key(0, ui.KeyEnter)
	waitUntil(t, tt, 2*time.Second, func() bool {
		return !app.savingGuidance.Peek() && !app.guidanceDirty.Get() && tt.Focused("AGENTS.md editor")
	})

	doc, err := svc.ReadGuidance(r1.ID)
	if err != nil {
		t.Fatalf("ReadGuidance: %v", err)
	}
	if doc.Content != expectedSaved {
		t.Fatalf("saved AGENTS.md mismatch:\ngot:  %q\nwant: %q", doc.Content, expectedSaved)
	}

	// Also verify Repo Skills tab switch focus restoration via keyboard-only.
	tabUntil(t, tt, "AGENTS.md", 10, true)
	tt.Key(0, ui.KeyRight) // Store
	tt.Key(0, ui.KeyRight) // Skills
	tt.Frame()
	if app.repoTab.Peek() != 3 || !tt.Focused("Skills") {
		t.Fatalf("expected repoTab=3 (Skills) and Skills tab focused, got tab=%d focused=%v", app.repoTab.Peek(), tt.Focused("Skills"))
	}

	const repoSkillSwitch = "Global claude skill code-review"
	tabUntil(t, tt, repoSkillSwitch, 10, false)
	tt.Key(0, ui.KeySpace)
	waitUntil(t, tt, 2*time.Second, func() bool {
		return tt.Focused(repoSkillSwitch) && tt.Checked(repoSkillSwitch)
	})

	assertNoUntracked(t, tt)
}

func TestUIKeyboardOnlyAddRepoDialog(t *testing.T) {
	_, app, _, _ := setupPopulatedUI(t)
	newRepoDir := makeGitRepo(t, "keyboard-added-repo")

	tt := ui.NewTester(app.View, 1100, 720)
	defer tt.Close()
	tt.Frame()

	// Tab to "+ Add Repo" button and open dialog with Enter.
	tabUntil(t, tt, "Add Repo", 10, false)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()

	if !app.addRepoOpen.Peek() {
		t.Fatalf("expected Add Repository dialog to open on Enter")
	}
	if !tt.Focused("Repository path") {
		t.Fatalf("expected auto-focus on Repository path input when dialog opens")
	}

	// Verify focus trap inside dialog: Tab cycles Repository path -> Browse -> Cancel -> Repository path.
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("Browse for repository") {
		t.Fatalf("expected focus on Browse for repository after Tab")
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("Cancel") {
		t.Fatalf("expected focus on Cancel after second Tab")
	}
	tt.Key(0, ui.KeyTab)
	tt.Frame()
	if !tt.Focused("Repository path") {
		t.Fatalf("expected focus to wrap back to Repository path inside dialog")
	}

	// Press Escape to close dialog and verify focus returns to "Add Repo".
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if app.addRepoOpen.Peek() {
		t.Fatalf("expected dialog to close on Escape")
	}
	if !tt.Focused("Add Repo") {
		t.Fatalf("expected focus to return to Add Repo button after closing dialog with Escape")
	}

	// Re-open with Space, type valid repo path, and submit with Enter.
	tt.Key(0, ui.KeySpace)
	tt.Frame()
	if !app.addRepoOpen.Peek() || !tt.Focused("Repository path") {
		t.Fatalf("expected dialog open and Repository path focused on Space")
	}

	tt.Type(newRepoDir)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)

	waitUntil(t, tt, 3*time.Second, func() bool {
		return !app.addRepoOpen.Peek() && len(app.repos.Peek()) == 3 && tt.Focused("Add Repo")
	})

	if !tt.HasText("keyboard-added-repo") {
		t.Fatalf("expected newly added repository in UI; texts=%v", tt.Texts())
	}

	assertNoUntracked(t, tt)
}

func TestUIRenderFocusRingScreenshots(t *testing.T) {
	outDir := os.Getenv("HALO_FOCUS_SCREENSHOT_DIR")
	if outDir == "" {
		outDir = t.TempDir()
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir focus screenshot dir: %v", err)
	}

	cases := []struct {
		name     string
		themeIdx int
		dark     bool
		file     string
	}{
		{name: "light", themeIdx: 1, dark: false, file: "halo-ui-focus-light.png"},
		{name: "dark", themeIdx: 2, dark: true, file: "halo-ui-focus-dark.png"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, app, r1, _ := setupPopulatedUI(t)
			app.selectedRepoID.Set(r1.ID)
			app.repoTab.Set(1) // AGENTS.md
			app.themeIdx.Set(tc.themeIdx)
			if err := app.LoadSync(); err != nil {
				t.Fatalf("LoadSync: %v", err)
			}

			tt := ui.NewTester(app.View, 1100, 720)
			defer tt.Close()
			tt.SetDark(tc.dark)
			tt.Frame()

			// Tab via keyboard to the Mount button so a prominent native focus ring is painted.
			tabUntil(t, tt, "Mount", 12, false)
			tt.Frame()

			img := tt.Image()
			if img == nil {
				t.Fatalf("Tester.Image returned nil")
			}
			bounds := img.Bounds()
			if bounds.Dx() != 1100 || bounds.Dy() != 720 {
				t.Fatalf("screenshot bounds = %dx%d, want 1100x720", bounds.Dx(), bounds.Dy())
			}

			outPath := filepath.Join(outDir, tc.file)
			f, err := os.Create(outPath)
			if err != nil {
				t.Fatalf("create %s: %v", outPath, err)
			}
			if err := png.Encode(f, img); err != nil {
				f.Close()
				t.Fatalf("encode png %s: %v", outPath, err)
			}
			if err := f.Close(); err != nil {
				t.Fatalf("close %s: %v", outPath, err)
			}

			assertNoUntracked(t, tt)
		})
	}
}

func savePNG(t *testing.T, tt *ui.Tester, outPath string, wantW, wantH int) {
	t.Helper()
	img := tt.Image()
	if img == nil {
		t.Fatalf("Tester.Image returned nil for %s", outPath)
	}
	bounds := img.Bounds()
	if bounds.Dx() != wantW || bounds.Dy() != wantH {
		t.Fatalf("screenshot %s bounds = %dx%d, want %dx%d", outPath, bounds.Dx(), bounds.Dy(), wantW, wantH)
	}
	f, err := os.Create(outPath)
	if err != nil {
		t.Fatalf("create %s: %v", outPath, err)
	}
	if err := png.Encode(f, img); err != nil {
		f.Close()
		t.Fatalf("encode png %s: %v", outPath, err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close %s: %v", outPath, err)
	}
}

func TestUIRenderResponsiveScreenshots(t *testing.T) {
	outDir := os.Getenv("HALO_SCREENSHOT_DIR")
	if outDir == "" {
		outDir = t.TempDir()
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		t.Fatalf("mkdir screenshot dir: %v", err)
	}

	type shotSpec struct {
		name         string
		width        int
		height       int
		themeIdx     int
		dark         bool
		nav          string
		repoTab      int
		mobileDetail bool
		addRepoOpen  bool
	}

	shots := []shotSpec{
		// 1440x900 wide desktop (light & key dark views)
		{name: "1440-repos-overview.png", width: 1440, height: 900, themeIdx: 1, dark: false, nav: navRepos, repoTab: 0},
		{name: "1440-repos-overview-dark.png", width: 1440, height: 900, themeIdx: 2, dark: true, nav: navRepos, repoTab: 0},
		{name: "1440-repos-agents.png", width: 1440, height: 900, themeIdx: 1, dark: false, nav: navRepos, repoTab: 1},
		{name: "1440-repos-agents-dark.png", width: 1440, height: 900, themeIdx: 2, dark: true, nav: navRepos, repoTab: 1},
		{name: "1440-repos-store.png", width: 1440, height: 900, themeIdx: 1, dark: false, nav: navRepos, repoTab: 2},
		{name: "1440-repos-skills.png", width: 1440, height: 900, themeIdx: 1, dark: false, nav: navRepos, repoTab: 3},
		{name: "1440-add-repo-modal.png", width: 1440, height: 900, themeIdx: 1, dark: false, nav: navRepos, repoTab: 0, addRepoOpen: true},
		{name: "1440-skills.png", width: 1440, height: 900, themeIdx: 1, dark: false, nav: navSkills},
		{name: "1440-doctor.png", width: 1440, height: 900, themeIdx: 1, dark: false, nav: navDoctor},
		{name: "1440-doctor-dark.png", width: 1440, height: 900, themeIdx: 2, dark: true, nav: navDoctor},

		// 390x844 compact viewport
		{name: "390-repos-list.png", width: 390, height: 844, themeIdx: 1, dark: false, nav: navRepos, repoTab: 0, mobileDetail: false},
		{name: "390-repos-overview.png", width: 390, height: 844, themeIdx: 1, dark: false, nav: navRepos, repoTab: 0, mobileDetail: true},
		{name: "390-repos-agents.png", width: 390, height: 844, themeIdx: 1, dark: false, nav: navRepos, repoTab: 1, mobileDetail: true},
		{name: "390-repos-store.png", width: 390, height: 844, themeIdx: 1, dark: false, nav: navRepos, repoTab: 2, mobileDetail: true},
		{name: "390-repos-skills.png", width: 390, height: 844, themeIdx: 1, dark: false, nav: navRepos, repoTab: 3, mobileDetail: true},
		{name: "390-add-repo-modal.png", width: 390, height: 844, themeIdx: 1, dark: false, nav: navRepos, repoTab: 0, mobileDetail: false, addRepoOpen: true},
		{name: "390-skills.png", width: 390, height: 844, themeIdx: 1, dark: false, nav: navSkills},
		{name: "390-doctor.png", width: 390, height: 844, themeIdx: 1, dark: false, nav: navDoctor},
		{name: "390-doctor-dark.png", width: 390, height: 844, themeIdx: 2, dark: true, nav: navDoctor},
	}

	for _, sc := range shots {
		t.Run(sc.name, func(t *testing.T) {
			_, app, r1, _ := setupPopulatedUI(t)
			app.selectedRepoID.Set(r1.ID)
			app.nav.Set(sc.nav)
			app.repoTab.Set(sc.repoTab)
			app.mobileShowDetail.Set(sc.mobileDetail)
			app.themeIdx.Set(sc.themeIdx)
			if err := app.LoadSync(); err != nil {
				t.Fatalf("LoadSync: %v", err)
			}

			tt := ui.NewTester(app.View, float32(sc.width), float32(sc.height))
			defer tt.Close()
			tt.SetDark(sc.dark)
			if sc.addRepoOpen {
				app.openAddRepoDialog()
			}
			tt.Frame()

			savePNG(t, tt, filepath.Join(outDir, sc.name), sc.width, sc.height)
			assertNoUntracked(t, tt)
		})
	}
}

func TestUIKeyboardOnlyCompactResponsiveFlow(t *testing.T) {
	_, app, _, _ := setupPopulatedUI(t)

	tt := ui.NewTester(app.View, 390, 844)
	defer tt.Close()
	tt.Frame()

	// Compact mode starts on repo list; open detail via keyboard on Open Details button.
	tabUntil(t, tt, "Open repository details", 15, false)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if !app.mobileShowDetail.Peek() {
		t.Fatalf("expected mobileShowDetail=true after activating Open repository details")
	}

	// Return to repo list via keyboard on Back to repositories button.
	tabUntil(t, tt, "Back to repositories", 15, false)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.mobileShowDetail.Peek() {
		t.Fatalf("expected mobileShowDetail=false after activating Back to repositories")
	}

	// Switch to Doctor via compact nav bar button using keyboard.
	tabUntil(t, tt, "Doctor", 15, true)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if app.nav.Peek() != navDoctor {
		t.Fatalf("expected nav=%q in compact mode, got %q", navDoctor, app.nav.Peek())
	}

	assertNoUntracked(t, tt)
}

func TestMultiStoreSettings(t *testing.T) {
	_, app, repo, _ := setupPopulatedUI(t)
	tt := ui.NewTester(app.View, 1100, 720)
	defer tt.Close()
	if err := tt.Click("Settings"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Append Markdown"); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, tt, 3*time.Second, func() bool {
		r, ok := findRepoByID(app.repos.Peek(), repo.ID)
		return ok && r.Policy == "append"
	})
	assertNoUntracked(t, tt)
}
