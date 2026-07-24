package mount

import (
	"os"
	"path/filepath"
	"syscall"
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

// branchFor must always send a managed top-level name to the store, even when
// the repo owns the root, while non-managed root entries still follow the
// path-preserving repo-first rule.
func TestBranchForManagedRouting(t *testing.T) {
	repo, store := t.TempDir(), t.TempDir()
	r := &uroot{repo: repo, store: store, managed: []string{"CLAUDE.md", ".claude"}} // both roots exist; repo owns "".

	cases := []struct {
		name      string
		parentRel string
		entry     string
		want      string
	}{
		{"recreated CLAUDE.md at root -> store", "", "CLAUDE.md", store},
		{"new .claude at root -> store", "", ".claude", store},
		{"non-managed root file -> repo", "", "main.go", repo},
		{"managed name in subdir is not special", "src", "CLAUDE.md", repo},
	}
	if err := os.MkdirAll(filepath.Join(repo, "src"), 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := r.branchFor(c.parentRel, c.entry); got != c.want {
			t.Errorf("%s: branchFor(%q,%q) = %q, want %q", c.name, c.parentRel, c.entry, got, c.want)
		}
	}
}

func TestBranchForCodexManagedRouting(t *testing.T) {
	repo, store := t.TempDir(), t.TempDir()
	r := &uroot{
		repo:    repo,
		store:   store,
		managed: []string{"AGENTS.md", "AGENTS.override.md", ".agents"},
	}
	for _, name := range r.managed {
		if got := r.branchFor("", name); got != store {
			t.Errorf("branchFor(%q) = %q, want store %q", name, got, store)
		}
	}
	if got := r.branchFor("", ".codex"); got != repo {
		t.Errorf("unmanaged .codex routed to %q, want repo %q", got, repo)
	}
}

// branchFor must route children of a directory by the VISIBLE parent's branch.
// When a dir exists in BOTH branches, resolve() surfaces the store copy, so its
// new children must land in the store too -- not in the hidden repo dir, which
// would leak managed content into the repo. (Routing by mere repo presence, as
// createBranch does, would pick the repo and regress this.)
func TestBranchForStoreShadowedParent(t *testing.T) {
	repo, store := t.TempDir(), t.TempDir()
	// .claude exists in both branches; the store copy is the visible one.
	if err := os.MkdirAll(filepath.Join(repo, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(store, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &uroot{repo: repo, store: store, managed: []string{"CLAUDE.md", ".claude"}}

	if got := r.branchFor(".claude", "x.md"); got != store {
		t.Errorf("branchFor(.claude, x.md) = %q, want store %q", got, store)
	}
	// Sanity: with the same layout, createBranch (the old rule) would mis-route
	// to the repo, which is exactly the bug branchFor now avoids.
	if got := r.createBranch(".claude"); got != repo {
		t.Errorf("createBranch(.claude) = %q, want repo %q (documents the bug)", got, repo)
	}
}

// NOTE: Setattr (timestamps/ownership) and Readdir error propagation are live
// FUSE behaviors exercised through a real *node and mounted filesystem; they are
// not unit-tested here, which would require standing up an actual mount.

// renameDstBranch must keep renames inside the source's branch: overwriting a
// store-backed file from the repo is refused (EXDEV), same-branch overwrites
// and new destinations are allowed in the owning branch.
func TestRenameDstBranch(t *testing.T) {
	repo, store := t.TempDir(), t.TempDir()
	// CLAUDE.md is store-backed and visible; a repo "draft.md" is the source.
	mkfile(t, filepath.Join(store, "CLAUDE.md"))
	mkfile(t, filepath.Join(repo, "draft.md"))
	mkfile(t, filepath.Join(repo, "other.md"))
	r := &uroot{repo: repo, store: store, managed: []string{"CLAUDE.md", ".claude"}}

	repoSrc := filepath.Join(repo, "draft.md")
	storeSrc := filepath.Join(store, "CLAUDE.md")

	// Repo source over the visible store CLAUDE.md: cross-branch, must refuse.
	if _, errno := r.renameDstBranch(repoSrc, "", "CLAUDE.md"); errno != syscall.EXDEV {
		t.Errorf("repo->store overwrite: errno = %v, want EXDEV", errno)
	}
	// Store source over the store CLAUDE.md: same branch, allowed in store.
	if br, errno := r.renameDstBranch(storeSrc, "", "CLAUDE.md"); errno != 0 || br != store {
		t.Errorf("store->store overwrite: (%q,%v), want store,0", br, errno)
	}
	// Repo source to a new managed name at root: branchFor sends it to the store,
	// which is cross-branch from the repo source, so it must be refused.
	if _, errno := r.renameDstBranch(repoSrc, "", ".claude"); errno != syscall.EXDEV {
		t.Errorf("repo->new managed: errno = %v, want EXDEV", errno)
	}
	// Repo source over an existing repo file: same branch, allowed in repo.
	if br, errno := r.renameDstBranch(repoSrc, "", "other.md"); errno != 0 || br != repo {
		t.Errorf("repo->repo overwrite: (%q,%v), want repo,0", br, errno)
	}
	// Repo source to a brand-new non-managed root entry: allowed in repo.
	if br, errno := r.renameDstBranch(repoSrc, "", "new.md"); errno != 0 || br != repo {
		t.Errorf("repo->new repo file: (%q,%v), want repo,0", br, errno)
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
