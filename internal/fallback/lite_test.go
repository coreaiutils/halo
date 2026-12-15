package fallback

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRunGenericAgentAndCleanup(t *testing.T) {
	repo, store := t.TempDir(), t.TempDir()
	managed := []string{"CLAUDE.md", "AGENTS.md"}
	for _, name := range managed {
		if err := os.WriteFile(filepath.Join(store, name), []byte("context"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	marker := filepath.Join(t.TempDir(), "cwd")
	script := `test -L CLAUDE.md && test -L AGENTS.md && pwd > "$1"`
	if err := Run(repo, store, managed, nil, "sh", []string{"-c", script, "halo-test", marker}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(marker)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(data); got != repo+"\n" {
		t.Fatalf("child cwd = %q, want %q", got, repo+"\n")
	}
	for _, name := range managed {
		if _, err := os.Lstat(filepath.Join(repo, name)); !os.IsNotExist(err) {
			t.Fatalf("%s link was not cleaned up: %v", name, err)
		}
	}
}

func TestRunProjectsRootAliasAndCleansUp(t *testing.T) {
	repo, store := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(store, "AGENTS.md"), []byte("canonical"), 0o644); err != nil {
		t.Fatal(err)
	}
	managed := []string{"AGENTS.md", "CLAUDE.md"}
	projs := []Projection{
		{Virtual: "CLAUDE.md", Target: "AGENTS.md"},
		{Virtual: ".claude/skills", Target: ".agents/skills"},
	}
	out := filepath.Join(t.TempDir(), "content")
	script := `test -L AGENTS.md && test -L CLAUDE.md && cat CLAUDE.md > "$1"`
	if err := Run(repo, store, managed, projs, "sh", []string{"-c", script, "halo-test", out}); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "canonical" {
		t.Fatalf("projected CLAUDE.md content = %q, want canonical", data)
	}
	for _, name := range managed {
		if _, err := os.Lstat(filepath.Join(repo, name)); !os.IsNotExist(err) {
			t.Fatalf("%s link was not cleaned up: %v", name, err)
		}
	}
}

// removeIfOurLink is the only thing in lite mode that deletes paths in the
// user's repo. It must remove ONLY symlinks that point into the store, never a
// real file and never a symlink that points elsewhere.
func TestRemoveIfOurLink(t *testing.T) {
	repo, store := t.TempDir(), t.TempDir()
	storeFile := filepath.Join(store, "CLAUDE.md")
	if err := os.WriteFile(storeFile, []byte("ctx"), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Run("removes our symlink into the store", func(t *testing.T) {
		link := filepath.Join(repo, "CLAUDE.md")
		if err := os.Symlink(storeFile, link); err != nil {
			t.Fatal(err)
		}
		if err := removeIfOurLink(link, store); err != nil {
			t.Fatalf("removing our link should succeed: %v", err)
		}
		if _, err := os.Lstat(link); !os.IsNotExist(err) {
			t.Fatal("halo symlink should have been removed")
		}
	})

	t.Run("never deletes a real file", func(t *testing.T) {
		real := filepath.Join(repo, "real.md")
		if err := os.WriteFile(real, []byte("user data"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := removeIfOurLink(real, store); err != nil {
			t.Fatalf("a no-op on a real file is not an error: %v", err)
		}
		if _, err := os.Lstat(real); err != nil {
			t.Fatal("a real file must never be removed")
		}
	})

	t.Run("never deletes a symlink pointing outside the store", func(t *testing.T) {
		outside := filepath.Join(t.TempDir(), "elsewhere")
		if err := os.WriteFile(outside, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(repo, "foreign")
		if err := os.Symlink(outside, link); err != nil {
			t.Fatal(err)
		}
		if err := removeIfOurLink(link, store); err != nil {
			t.Fatalf("a no-op on a foreign symlink is not an error: %v", err)
		}
		if _, err := os.Lstat(link); err != nil {
			t.Fatal("a symlink pointing outside the store must not be removed")
		}
	})

	t.Run("never deletes a link escaping via a symlinked store component", func(t *testing.T) {
		// `escape` lives inside the store but points to an external dir, so a
		// target of store/escape/foo is lexically "inside" yet really escapes.
		external := t.TempDir()
		if err := os.WriteFile(filepath.Join(external, "foo"), []byte("data"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(external, filepath.Join(store, "escape")); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(repo, "escape-link")
		if err := os.Symlink(filepath.Join(store, "escape", "foo"), link); err != nil {
			t.Fatal(err)
		}
		if err := removeIfOurLink(link, store); err != nil {
			t.Fatalf("a no-op on an escaping link is not an error: %v", err)
		}
		if _, err := os.Lstat(link); err != nil {
			t.Fatal("a link resolving outside the store must not be removed")
		}
	})

	t.Run("removes our link even when the store entry is itself a symlink", func(t *testing.T) {
		// A genuine halo link points AT store/<name>; whether that store entry is
		// itself a symlink (here, to external content) is irrelevant to ownership —
		// the link is still ours and must be cleaned up, not followed and kept.
		external := filepath.Join(t.TempDir(), "real-claude.md")
		if err := os.WriteFile(external, []byte("ctx"), 0o644); err != nil {
			t.Fatal(err)
		}
		storeEntry := filepath.Join(store, "LINKED.md")
		if err := os.Symlink(external, storeEntry); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(repo, "LINKED.md")
		if err := os.Symlink(storeEntry, link); err != nil {
			t.Fatal(err)
		}
		if err := removeIfOurLink(link, store); err != nil {
			t.Fatalf("removing our link should succeed: %v", err)
		}
		if _, err := os.Lstat(link); !os.IsNotExist(err) {
			t.Fatal("our link must be removed even when the store entry is a symlink")
		}
	})

	t.Run("removes a dangling halo link whose store file was deleted", func(t *testing.T) {
		// halo links point straight at store/<name>; if the store file is gone
		// the link dangles but is still ours and must be cleaned up.
		gone := filepath.Join(store, "GONE.md")
		link := filepath.Join(repo, "GONE.md")
		if err := os.Symlink(gone, link); err != nil {
			t.Fatal(err)
		}
		if err := removeIfOurLink(link, store); err != nil {
			t.Fatalf("removing a dangling halo link should succeed: %v", err)
		}
		if _, err := os.Lstat(link); !os.IsNotExist(err) {
			t.Fatal("a dangling halo link should have been removed")
		}
	})
}
