package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// Migrate moves every skill dir from src into dst. If a name already exists
// in dst, it must refuse rather than clobber, and it must never leave a
// partial move behind.
func TestMigrate(t *testing.T) {
	t.Run("moves skill directories into the library", func(t *testing.T) {
		src, dst := t.TempDir(), t.TempDir()
		mkSkill(t, src, "golang")
		writeFile(t, filepath.Join(src, "golang", "SKILL.md"), "go stuff")
		mkSkill(t, src, "postgres")

		moved, err := Migrate(src, dst)
		if err != nil {
			t.Fatal(err)
		}
		if len(moved) != 2 || moved[0] != "golang" || moved[1] != "postgres" {
			t.Fatalf("moved = %v, want [golang postgres]", moved)
		}
		if _, err := os.Lstat(filepath.Join(src, "golang")); !os.IsNotExist(err) {
			t.Fatal("golang should be gone from src")
		}
		got, err := os.ReadFile(filepath.Join(dst, "golang", "SKILL.md"))
		if err != nil || string(got) != "go stuff" {
			t.Fatalf("dst content = %q,%v, want src content", got, err)
		}
	})

	t.Run("refuses to clobber when a name exists in both", func(t *testing.T) {
		src, dst := t.TempDir(), t.TempDir()
		mkSkill(t, src, "golang")
		writeFile(t, filepath.Join(src, "golang", "SKILL.md"), "src version")
		mkSkill(t, dst, "golang")
		writeFile(t, filepath.Join(dst, "golang", "SKILL.md"), "dst version")

		if _, err := Migrate(src, dst); err == nil {
			t.Fatal("Migrate must error when the name exists in both")
		}
		if b, _ := os.ReadFile(filepath.Join(src, "golang", "SKILL.md")); string(b) != "src version" {
			t.Fatalf("src copy altered: %q", b)
		}
		if b, _ := os.ReadFile(filepath.Join(dst, "golang", "SKILL.md")); string(b) != "dst version" {
			t.Fatalf("dst copy altered: %q", b)
		}
	})

	t.Run("preflight prevents a partial move when a later name clobbers", func(t *testing.T) {
		// "golang" sorts before "postgres"; postgres already exists in dst and
		// must be refused, but the preflight has to catch this BEFORE golang
		// moves, or a partial migration leaves golang duplicated nowhere useful.
		src, dst := t.TempDir(), t.TempDir()
		mkSkill(t, src, "golang")
		mkSkill(t, src, "postgres")
		mkSkill(t, dst, "postgres")

		moved, err := Migrate(src, dst)
		if err == nil {
			t.Fatal("Migrate must error when a later name exists in both")
		}
		if len(moved) != 0 {
			t.Fatalf("moved = %v, want nothing moved", moved)
		}
		if _, err := os.Lstat(filepath.Join(src, "golang")); err != nil {
			t.Fatal("src/golang should still be present")
		}
		if _, err := os.Lstat(filepath.Join(dst, "golang")); !os.IsNotExist(err) {
			t.Fatal("dst/golang must not exist")
		}
	})

	t.Run("missing src is not an error", func(t *testing.T) {
		moved, err := Migrate(filepath.Join(t.TempDir(), "does-not-exist"), t.TempDir())
		if err != nil || moved != nil {
			t.Fatalf("Migrate = %v,%v, want nil,nil", moved, err)
		}
	})
}

// Preflight lets a caller (e.g. `halo skills migrate --dry-run`) surface
// exactly what Migrate would do, including a collision it would refuse,
// without touching the filesystem.
func TestPreflight(t *testing.T) {
	t.Run("reports the names that would move", func(t *testing.T) {
		src, dst := t.TempDir(), t.TempDir()
		mkSkill(t, src, "golang")
		mkSkill(t, src, "postgres")

		names, err := Preflight(src, dst)
		if err != nil {
			t.Fatal(err)
		}
		if len(names) != 2 || names[0] != "golang" || names[1] != "postgres" {
			t.Fatalf("names = %v, want [golang postgres]", names)
		}
		// Preflight must not touch the filesystem.
		if _, err := os.Lstat(filepath.Join(src, "golang")); err != nil {
			t.Fatal("src/golang should be untouched by Preflight")
		}
		if _, err := os.Lstat(dst); err == nil {
			if entries, _ := os.ReadDir(dst); len(entries) != 0 {
				t.Fatal("Preflight must not create anything in dst")
			}
		}
	})

	t.Run("surfaces a collision without moving anything", func(t *testing.T) {
		src, dst := t.TempDir(), t.TempDir()
		mkSkill(t, src, "golang")
		mkSkill(t, dst, "golang")

		if _, err := Preflight(src, dst); err == nil {
			t.Fatal("Preflight should report the collision, matching what Migrate would refuse")
		}
		if _, err := os.Lstat(filepath.Join(src, "golang")); err != nil {
			t.Fatal("src/golang should be untouched by Preflight")
		}
	})
}

// MoveNames lets a caller reuse a single Preflight result across a
// confirmation prompt and the actual move, instead of re-running Preflight
// (which could see a src that changed in between and move a different set
// than what was previewed).
func TestMoveNames(t *testing.T) {
	t.Run("moves exactly the given names", func(t *testing.T) {
		src, dst := t.TempDir(), t.TempDir()
		mkSkill(t, src, "golang")
		writeFile(t, filepath.Join(src, "golang", "SKILL.md"), "go stuff")
		mkSkill(t, src, "postgres")
		mkSkill(t, src, "mysql") // deliberately not in names, must be left alone

		moved, err := MoveNames(src, dst, []string{"golang", "postgres"})
		if err != nil {
			t.Fatal(err)
		}
		if len(moved) != 2 || moved[0] != "golang" || moved[1] != "postgres" {
			t.Fatalf("moved = %v, want [golang postgres]", moved)
		}
		if _, err := os.Lstat(filepath.Join(src, "mysql")); err != nil {
			t.Fatal("mysql was not in names and must be left in src")
		}
		if _, err := os.Lstat(filepath.Join(dst, "mysql")); !os.IsNotExist(err) {
			t.Fatal("mysql was not in names and must not appear in dst")
		}
	})

	t.Run("rolls back already-moved names when a later one fails", func(t *testing.T) {
		src, dst := t.TempDir(), t.TempDir()
		mkSkill(t, src, "golang")
		mkSkill(t, src, "postgres")
		// A regular file at dst/postgres makes the rename of the postgres
		// directory onto it fail deterministically (MoveNames doesn't
		// preflight, so it only discovers this mid-move).
		if err := os.WriteFile(filepath.Join(dst, "postgres"), []byte("in the way"), 0o644); err != nil {
			t.Fatal(err)
		}

		moved, err := MoveNames(src, dst, []string{"golang", "postgres"})
		if err == nil {
			t.Fatal("MoveNames must error when a later name can't be renamed into dst")
		}
		if len(moved) != 0 {
			t.Fatalf("moved = %v, want nothing left moved after rollback", moved)
		}
		if _, err := os.Lstat(filepath.Join(src, "golang")); err != nil {
			t.Fatal("golang should have been rolled back into src")
		}
	})

	t.Run("empty names is a no-op", func(t *testing.T) {
		moved, err := MoveNames(t.TempDir(), t.TempDir(), nil)
		if err != nil || moved != nil {
			t.Fatalf("MoveNames = %v,%v, want nil,nil", moved, err)
		}
	})
}
