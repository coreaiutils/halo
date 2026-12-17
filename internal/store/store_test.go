package store

import (
	"os"
	"path/filepath"
	"testing"
)

var managedNames = []string{"AGENTS.md", ".agents"}

const starter = "# Project context\n"

// MoveIn relocates managed files from the repo into the store. If a name exists
// in BOTH, it must refuse rather than clobber either copy.
func TestMoveIn(t *testing.T) {
	t.Run("moves a managed file out of the repo", func(t *testing.T) {
		repo, store := t.TempDir(), t.TempDir()
		src := filepath.Join(repo, "AGENTS.md")
		if err := os.WriteFile(src, []byte("repo ctx"), 0o644); err != nil {
			t.Fatal(err)
		}
		moved, err := MoveIn(repo, store, managedNames)
		if err != nil {
			t.Fatal(err)
		}
		if len(moved) != 1 || moved[0] != "AGENTS.md" {
			t.Fatalf("moved = %v, want [AGENTS.md]", moved)
		}
		if _, err := os.Lstat(src); !os.IsNotExist(err) {
			t.Fatal("source should be gone from the repo")
		}
		got, err := os.ReadFile(filepath.Join(store, "AGENTS.md"))
		if err != nil || string(got) != "repo ctx" {
			t.Fatalf("store copy = %q,%v, want repo content", got, err)
		}
	})

	t.Run("refuses to clobber when the name exists in both", func(t *testing.T) {
		repo, store := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("repo"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(store, "AGENTS.md"), []byte("store"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := MoveIn(repo, store, managedNames); err == nil {
			t.Fatal("MoveIn must error when the file exists in both branches")
		}
		// Neither copy may be touched on refusal.
		if b, _ := os.ReadFile(filepath.Join(repo, "AGENTS.md")); string(b) != "repo" {
			t.Fatalf("repo copy altered: %q", b)
		}
		if b, _ := os.ReadFile(filepath.Join(store, "AGENTS.md")); string(b) != "store" {
			t.Fatalf("store copy altered: %q", b)
		}
	})

	t.Run("preflight prevents a partial move when a later name clobbers", func(t *testing.T) {
		// Managed order is {AGENTS.md, .agents}. AGENTS.md is processed first and
		// would move cleanly, but .agents already exists in the store and must be
		// refused. The preflight has to catch this BEFORE moving AGENTS.md, or
		// init leaves the repo half-mutated.
		repo, store := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("repo ctx"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(repo, ".agents"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(store, ".agents"), 0o755); err != nil {
			t.Fatal(err)
		}
		moved, err := MoveIn(repo, store, managedNames)
		if err == nil {
			t.Fatal("MoveIn must error when a managed name exists in both")
		}
		if len(moved) != 0 {
			t.Fatalf("moved = %v, want nothing moved", moved)
		}
		// AGENTS.md must NOT have been pulled out of the repo by the early pass.
		if _, err := os.Lstat(filepath.Join(repo, "AGENTS.md")); err != nil {
			t.Fatalf("repo/AGENTS.md should still be present, got err=%v", err)
		}
		// And it must NOT have leaked into the store.
		if _, err := os.Lstat(filepath.Join(store, "AGENTS.md")); !os.IsNotExist(err) {
			t.Fatalf("store/AGENTS.md must not exist, got err=%v", err)
		}
	})

	t.Run("refuses a symlinked managed entry and leaves it in place", func(t *testing.T) {
		repo, store := t.TempDir(), t.TempDir()
		// A repo AGENTS.md that is a symlink to external content must not be
		// pulled into the store, or halo would expose the link's target.
		target := filepath.Join(t.TempDir(), "external.md")
		if err := os.WriteFile(target, []byte("external secret"), 0o644); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(repo, "AGENTS.md")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		moved, err := MoveIn(repo, store, managedNames)
		if err == nil {
			t.Fatal("MoveIn must error on a symlinked managed entry")
		}
		if len(moved) != 0 {
			t.Fatalf("moved = %v, want nothing moved", moved)
		}
		// The symlink must still be present and untouched in the repo.
		if fi, lerr := os.Lstat(link); lerr != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("symlink should remain in the repo: fi=%v, err=%v", fi, lerr)
		}
		// And nothing should have been written into the store.
		if _, serr := os.Lstat(filepath.Join(store, "AGENTS.md")); !os.IsNotExist(serr) {
			t.Fatalf("store must stay empty, got err=%v", serr)
		}
	})
}

// Scaffold seeds a starter AGENTS.md only when the store has no managed files,
// and must never overwrite an already-populated store.
func TestScaffold(t *testing.T) {
	t.Run("creates starter in an empty store", func(t *testing.T) {
		store := t.TempDir()
		created, err := Scaffold(store, managedNames, "AGENTS.md", starter)
		if err != nil || !created {
			t.Fatalf("Scaffold = %v,%v, want true,nil", created, err)
		}
		if _, err := os.Stat(filepath.Join(store, "AGENTS.md")); err != nil {
			t.Fatal("starter AGENTS.md should exist")
		}
	})

	t.Run("leaves a populated store untouched", func(t *testing.T) {
		store := t.TempDir()
		existing := filepath.Join(store, "AGENTS.md")
		if err := os.WriteFile(existing, []byte("mine"), 0o644); err != nil {
			t.Fatal(err)
		}
		created, err := Scaffold(store, managedNames, "AGENTS.md", starter)
		if err != nil || created {
			t.Fatalf("Scaffold = %v,%v, want false,nil", created, err)
		}
		if b, _ := os.ReadFile(existing); string(b) != "mine" {
			t.Fatalf("existing content overwritten: %q", b)
		}
	})

	t.Run("scaffolds Codex independently of existing Claude context", func(t *testing.T) {
		store := t.TempDir()
		if err := os.WriteFile(filepath.Join(store, "CLAUDE.md"), []byte("claude"), 0o644); err != nil {
			t.Fatal(err)
		}
		created, err := Scaffold(
			store,
			[]string{"AGENTS.md", "AGENTS.override.md", ".agents"},
			"AGENTS.md",
			"# Codex\n",
		)
		if err != nil || !created {
			t.Fatalf("Scaffold Codex = %v,%v, want true,nil", created, err)
		}
		if data, err := os.ReadFile(filepath.Join(store, "AGENTS.md")); err != nil || string(data) != "# Codex\n" {
			t.Fatalf("starter AGENTS.md = %q,%v", data, err)
		}
	})
}

func TestMoveInOverridePreflightIsAtomic(t *testing.T) {
	repo, storeDir := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.override.md"), []byte("repo override"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, "AGENTS.md"), []byte("repo Codex"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(storeDir, "AGENTS.md"), []byte("store Codex"), 0o644); err != nil {
		t.Fatal(err)
	}
	managed := []string{"AGENTS.override.md", "AGENTS.md", ".agents"}
	moved, err := MoveIn(repo, storeDir, managed)
	if err == nil || len(moved) != 0 {
		t.Fatalf("MoveIn = %v,%v, want no moves and an error", moved, err)
	}
	if data, err := os.ReadFile(filepath.Join(repo, "AGENTS.override.md")); err != nil || string(data) != "repo override" {
		t.Fatalf("repo AGENTS.override.md changed: %q,%v", data, err)
	}
}
