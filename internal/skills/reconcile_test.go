package skills

import (
	"os"
	"path/filepath"
	"testing"
)

// mkSkill creates a minimal library skill directory at library/name.
func mkSkill(t *testing.T, library, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(library, name), 0o755); err != nil {
		t.Fatal(err)
	}
}

// Reconcile is the shared primitive behind both the global skill set
// (target = ~/.claude/skills) and a repo's project-tier set (target =
// <store>/.claude/skills). It doesn't know which tier it's serving, so one
// generic test suite covers both call sites.
func TestReconcile(t *testing.T) {
	t.Run("adds a symlink for a newly selected skill", func(t *testing.T) {
		target, library := t.TempDir(), t.TempDir()
		mkSkill(t, library, "golang")
		if err := Reconcile(target, library, []string{"golang"}); err != nil {
			t.Fatal(err)
		}
		fi, err := os.Lstat(filepath.Join(target, "golang"))
		if err != nil || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("golang should be a symlink in target: fi=%v, err=%v", fi, err)
		}
	})

	t.Run("removes a stale halo-owned symlink when no longer selected", func(t *testing.T) {
		target, library := t.TempDir(), t.TempDir()
		mkSkill(t, library, "golang")
		if err := Reconcile(target, library, []string{"golang"}); err != nil {
			t.Fatal(err)
		}
		if err := Reconcile(target, library, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(filepath.Join(target, "golang")); !os.IsNotExist(err) {
			t.Fatal("stale halo-owned symlink should have been removed")
		}
	})

	t.Run("never deletes a foreign directory and reports the collision", func(t *testing.T) {
		target, library := t.TempDir(), t.TempDir()
		mkSkill(t, library, "golang")
		if err := os.Mkdir(filepath.Join(target, "golang"), 0o755); err != nil {
			t.Fatal(err)
		}
		err := Reconcile(target, library, []string{"golang"})
		if err == nil {
			t.Fatal("Reconcile should report a collision on a foreign entry")
		}
		fi, lerr := os.Lstat(filepath.Join(target, "golang"))
		if lerr != nil || fi.Mode()&os.ModeSymlink != 0 {
			t.Fatalf("foreign directory must remain a real directory: fi=%v, err=%v", fi, lerr)
		}
	})

	t.Run("never removes a foreign symlink pointing outside the library", func(t *testing.T) {
		target, library := t.TempDir(), t.TempDir()
		outside := t.TempDir()
		link := filepath.Join(target, "golang")
		if err := os.Symlink(outside, link); err != nil {
			t.Fatal(err)
		}
		if err := Reconcile(target, library, nil); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(link); err != nil {
			t.Fatal("foreign symlink must not be removed")
		}
	})

	t.Run("idempotent across repeated calls with the same selection", func(t *testing.T) {
		target, library := t.TempDir(), t.TempDir()
		mkSkill(t, library, "golang")
		mkSkill(t, library, "postgres")
		selected := []string{"golang", "postgres"}
		if err := Reconcile(target, library, selected); err != nil {
			t.Fatal(err)
		}
		if err := Reconcile(target, library, selected); err != nil {
			t.Fatal(err)
		}
		entries, err := os.ReadDir(target)
		if err != nil {
			t.Fatal(err)
		}
		if len(entries) != 2 {
			t.Fatalf("target has %d entries, want 2", len(entries))
		}
	})

	t.Run("reports a missing library entry without failing the rest of the selection", func(t *testing.T) {
		target, library := t.TempDir(), t.TempDir()
		mkSkill(t, library, "golang")
		err := Reconcile(target, library, []string{"golang", "does-not-exist"})
		if err == nil {
			t.Fatal("Reconcile should report the missing library entry")
		}
		if _, lerr := os.Lstat(filepath.Join(target, "golang")); lerr != nil {
			t.Fatal("golang should still be linked despite the other name's failure")
		}
	})

	t.Run("rejects a name with a path separator instead of joining it into a path", func(t *testing.T) {
		target, library := t.TempDir(), t.TempDir()
		err := Reconcile(target, library, []string{"../escape"})
		if err == nil {
			t.Fatal("Reconcile should reject a name containing a path separator")
		}
		if _, lerr := os.Lstat(filepath.Join(filepath.Dir(target), "escape")); !os.IsNotExist(lerr) {
			t.Fatal("Reconcile must never create anything outside target from a malicious name")
		}
	})

	t.Run("self-heals a halo-owned link that points at the wrong library entry", func(t *testing.T) {
		target, library := t.TempDir(), t.TempDir()
		mkSkill(t, library, "golang")
		mkSkill(t, library, "postgres")
		// Simulate a stale link: "golang" in target actually points at
		// "postgres" in the library (e.g. left over from a bug or manual edit).
		if err := os.Symlink(filepath.Join(library, "postgres"), filepath.Join(target, "golang")); err != nil {
			t.Fatal(err)
		}
		if err := Reconcile(target, library, []string{"golang"}); err != nil {
			t.Fatal(err)
		}
		got, err := os.Readlink(filepath.Join(target, "golang"))
		if err != nil {
			t.Fatal(err)
		}
		want := filepath.Join(library, "golang")
		if got != want {
			t.Fatalf("golang link points at %q, want %q (self-heal should have relinked it)", got, want)
		}
	})

	t.Run("refuses a library entry that is a file, not a skill directory", func(t *testing.T) {
		target, library := t.TempDir(), t.TempDir()
		if err := os.WriteFile(filepath.Join(library, "golang"), []byte("not a skill dir"), 0o644); err != nil {
			t.Fatal(err)
		}
		err := Reconcile(target, library, []string{"golang"})
		if err == nil {
			t.Fatal("Reconcile should refuse a non-directory library entry")
		}
		if _, lerr := os.Lstat(filepath.Join(target, "golang")); !os.IsNotExist(lerr) {
			t.Fatal("Reconcile must not link a non-directory library entry")
		}
	})
}

func TestValidSkillName(t *testing.T) {
	cases := map[string]bool{
		"golang":      true,
		"alex-golang": true,
		"":            false,
		".":           false,
		"..":          false,
		"a/b":         false,
		"../escape":   false,
		"/etc/passwd": false,
	}
	for name, want := range cases {
		if got := ValidSkillName(name); got != want {
			t.Errorf("ValidSkillName(%q) = %v, want %v", name, got, want)
		}
	}
}
