package store

import (
	"os"
	"path/filepath"
	"testing"
)

// MoveIn relocates managed files from the repo into the store. If a name exists
// in BOTH, it must refuse rather than clobber either copy.
func TestMoveIn(t *testing.T) {
	t.Run("moves a managed file out of the repo", func(t *testing.T) {
		repo, store := t.TempDir(), t.TempDir()
		src := filepath.Join(repo, "CLAUDE.md")
		if err := os.WriteFile(src, []byte("repo ctx"), 0o644); err != nil {
			t.Fatal(err)
		}
		moved, err := MoveIn(repo, store)
		if err != nil {
			t.Fatal(err)
		}
		if len(moved) != 1 || moved[0] != "CLAUDE.md" {
			t.Fatalf("moved = %v, want [CLAUDE.md]", moved)
		}
		if _, err := os.Lstat(src); !os.IsNotExist(err) {
			t.Fatal("source should be gone from the repo")
		}
		got, err := os.ReadFile(filepath.Join(store, "CLAUDE.md"))
		if err != nil || string(got) != "repo ctx" {
			t.Fatalf("store copy = %q,%v, want repo content", got, err)
		}
	})

	t.Run("refuses to clobber when the name exists in both", func(t *testing.T) {
		repo, store := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(repo, "CLAUDE.md"), []byte("repo"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(store, "CLAUDE.md"), []byte("store"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := MoveIn(repo, store); err == nil {
			t.Fatal("MoveIn must error when the file exists in both branches")
		}
		// Neither copy may be touched on refusal.
		if b, _ := os.ReadFile(filepath.Join(repo, "CLAUDE.md")); string(b) != "repo" {
			t.Fatalf("repo copy altered: %q", b)
		}
		if b, _ := os.ReadFile(filepath.Join(store, "CLAUDE.md")); string(b) != "store" {
			t.Fatalf("store copy altered: %q", b)
		}
	})
}

// Scaffold seeds a starter CLAUDE.md only when the store has no managed files,
// and must never overwrite an already-populated store.
func TestScaffold(t *testing.T) {
	t.Run("creates starter in an empty store", func(t *testing.T) {
		store := t.TempDir()
		created, err := Scaffold(store)
		if err != nil || !created {
			t.Fatalf("Scaffold = %v,%v, want true,nil", created, err)
		}
		if _, err := os.Stat(filepath.Join(store, "CLAUDE.md")); err != nil {
			t.Fatal("starter CLAUDE.md should exist")
		}
	})

	t.Run("leaves a populated store untouched", func(t *testing.T) {
		store := t.TempDir()
		existing := filepath.Join(store, "CLAUDE.md")
		if err := os.WriteFile(existing, []byte("mine"), 0o644); err != nil {
			t.Fatal(err)
		}
		created, err := Scaffold(store)
		if err != nil || created {
			t.Fatalf("Scaffold = %v,%v, want false,nil", created, err)
		}
		if b, _ := os.ReadFile(existing); string(b) != "mine" {
			t.Fatalf("existing content overwritten: %q", b)
		}
	})
}
