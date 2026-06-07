package mount

import (
	"os"
	"path/filepath"
	"testing"
)

// mkfile writes an empty file, creating parents as needed.
func mkfile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
}

// resolve must prefer the store so AI files win, then fall back to the repo,
// and report absence when a path lives in neither branch.
func TestResolveStoreWins(t *testing.T) {
	repo, store := t.TempDir(), t.TempDir()
	// CLAUDE.md exists in both branches; the store copy must win.
	mkfile(t, filepath.Join(repo, "CLAUDE.md"))
	mkfile(t, filepath.Join(store, "CLAUDE.md"))
	mkfile(t, filepath.Join(repo, "src", "main.go")) // repo-only

	r := &uroot{repo: repo, store: store}

	got, ok := r.resolve("CLAUDE.md")
	if !ok || got != filepath.Join(store, "CLAUDE.md") {
		t.Fatalf("CLAUDE.md: got (%q,%v), want store path", got, ok)
	}
	got, ok = r.resolve("src/main.go")
	if !ok || got != filepath.Join(repo, "src", "main.go") {
		t.Fatalf("src/main.go: got (%q,%v), want repo path", got, ok)
	}
	if _, ok := r.resolve("nope"); ok {
		t.Fatal("resolve of a path in neither branch should be false")
	}
}

// createBranch is path-preserving: a new entry lands in the repo when the repo
// owns the parent directory (including the shared root), else in the store.
func TestCreateBranchRouting(t *testing.T) {
	repo, store := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(store, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &uroot{repo: repo, store: store}

	cases := []struct {
		parentRel string
		want      string
	}{
		{"", repo},         // root resolves repo-first
		{"src", repo},      // parent exists only in repo
		{".claude", store}, // parent exists only in store
	}
	for _, c := range cases {
		if got := r.createBranch(c.parentRel); got != c.want {
			t.Errorf("createBranch(%q) = %q, want %q", c.parentRel, got, c.want)
		}
	}
}

// withinBranch backs the cross-branch rename refusal: a destination that
// escapes its branch must be rejected so content never silently relocates
// between the repo and the store.
func TestWithinBranch(t *testing.T) {
	branch := t.TempDir()
	cases := []struct {
		name string
		abs  string
		want bool
	}{
		{"child", filepath.Join(branch, "a", "b"), true},
		{"branch itself", branch, true},
		{"escape via parent", filepath.Join(branch, "..", "other"), false},
		{"unrelated absolute", "/etc/passwd", false},
	}
	for _, c := range cases {
		if got := withinBranch(c.abs, branch); got != c.want {
			t.Errorf("%s: withinBranch(%q) = %v, want %v", c.name, c.abs, got, c.want)
		}
	}
}
