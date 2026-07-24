package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTrash(t *testing.T) {
	t.Run("moves the named skill directories into .trash", func(t *testing.T) {
		lib := t.TempDir()
		mkSkill(t, lib, "golang")
		mkSkill(t, lib, "postgres")

		if err := Trash(lib, []string{"golang"}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(filepath.Join(lib, "golang")); !os.IsNotExist(err) {
			t.Fatal("golang should be gone from the library")
		}
		if _, err := os.Lstat(filepath.Join(lib, ".trash", "golang")); err != nil {
			t.Fatal("golang should have moved into .trash")
		}
		if _, err := os.Lstat(filepath.Join(lib, "postgres")); err != nil {
			t.Fatal("postgres was not named and must remain")
		}
	})

	t.Run("errors on a name missing from the library without trashing anything", func(t *testing.T) {
		lib := t.TempDir()
		mkSkill(t, lib, "golang")

		if err := Trash(lib, []string{"golang", "does-not-exist"}); err == nil {
			t.Fatal("Trash must error when a name is missing from the library")
		}
		if _, err := os.Lstat(filepath.Join(lib, "golang")); err != nil {
			t.Fatal("golang should still be present: a missing name must abort before trashing")
		}
	})

	t.Run("rejects a name with a path separator", func(t *testing.T) {
		lib := t.TempDir()
		if err := Trash(lib, []string{"../escape"}); err == nil {
			t.Fatal("Trash should reject a name containing a path separator")
		}
	})

	t.Run("refuses a library entry that is a file, not a skill directory", func(t *testing.T) {
		lib := t.TempDir()
		if err := os.WriteFile(filepath.Join(lib, "golang"), []byte("not a skill dir"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := Trash(lib, []string{"golang"}); err == nil {
			t.Fatal("Trash should refuse a non-directory library entry")
		}
		if _, err := os.Lstat(filepath.Join(lib, "golang")); err != nil {
			t.Fatal("the file must be left alone when Trash refuses it")
		}
	})

	t.Run("purges older trash content from a prior call", func(t *testing.T) {
		lib := t.TempDir()
		mkSkill(t, lib, "golang")
		mkSkill(t, lib, "postgres")

		if err := Trash(lib, []string{"golang"}); err != nil {
			t.Fatal(err)
		}
		if err := Trash(lib, []string{"postgres"}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(filepath.Join(lib, ".trash", "golang")); !os.IsNotExist(err) {
			t.Fatal("golang from the prior Trash call should be purged")
		}
		if _, err := os.Lstat(filepath.Join(lib, ".trash", "postgres")); err != nil {
			t.Fatal("postgres should be in .trash")
		}
	})
}

func TestRestore(t *testing.T) {
	t.Run("moves everything in .trash back into the library", func(t *testing.T) {
		lib := t.TempDir()
		mkSkill(t, lib, "golang")
		mkSkill(t, lib, "postgres")
		if err := Trash(lib, []string{"golang", "postgres"}); err != nil {
			t.Fatal(err)
		}

		names, err := Restore(lib)
		if err != nil {
			t.Fatal(err)
		}
		if len(names) != 2 || names[0] != "golang" || names[1] != "postgres" {
			t.Fatalf("names = %v, want [golang postgres]", names)
		}
		if _, err := os.Lstat(filepath.Join(lib, "golang")); err != nil {
			t.Fatal("golang should be back in the library")
		}
		if _, err := os.Lstat(filepath.Join(lib, "postgres")); err != nil {
			t.Fatal("postgres should be back in the library")
		}
	})

	t.Run("empty trash restores nothing", func(t *testing.T) {
		lib := t.TempDir()
		names, err := Restore(lib)
		if err != nil || names != nil {
			t.Fatalf("Restore = %v,%v, want nil,nil", names, err)
		}
	})
}

func TestReferencingRules(t *testing.T) {
	rules := []Rule{
		{Match: "go.mod", Skills: []string{"golang", "postgres"}},
		{Match: "*.sql", Skills: []string{"postgres", "mysql"}},
		{Match: "*.rb", Skills: []string{"ruby"}},
	}

	got := ReferencingRules(rules, "postgres")
	if len(got) != 2 || got[0].Match != "go.mod" || got[1].Match != "*.sql" {
		t.Fatalf("ReferencingRules = %+v, want the go.mod and *.sql rules", got)
	}

	if got := ReferencingRules(rules, "does-not-exist"); got != nil {
		t.Fatalf("ReferencingRules = %+v, want nil for a name no rule selects", got)
	}
}
