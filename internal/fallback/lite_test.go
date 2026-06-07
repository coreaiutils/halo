package fallback

import (
	"os"
	"path/filepath"
	"testing"
)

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
}
