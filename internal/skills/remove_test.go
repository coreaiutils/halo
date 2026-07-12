package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRemove(t *testing.T) {
	t.Run("deletes the named skill directories", func(t *testing.T) {
		lib := t.TempDir()
		mkSkill(t, lib, "golang")
		mkSkill(t, lib, "postgres")

		if err := Remove(lib, []string{"golang"}); err != nil {
			t.Fatal(err)
		}
		if _, err := os.Lstat(filepath.Join(lib, "golang")); !os.IsNotExist(err) {
			t.Fatal("golang should be gone from the library")
		}
		if _, err := os.Lstat(filepath.Join(lib, "postgres")); err != nil {
			t.Fatal("postgres was not named and must remain")
		}
	})

	t.Run("errors on a name missing from the library without deleting anything", func(t *testing.T) {
		lib := t.TempDir()
		mkSkill(t, lib, "golang")

		if err := Remove(lib, []string{"golang", "does-not-exist"}); err == nil {
			t.Fatal("Remove must error when a name is missing from the library")
		}
		if _, err := os.Lstat(filepath.Join(lib, "golang")); err != nil {
			t.Fatal("golang should still be present: a missing name must abort before deleting")
		}
	})

	t.Run("rejects a name with a path separator", func(t *testing.T) {
		lib := t.TempDir()
		if err := Remove(lib, []string{"../escape"}); err == nil {
			t.Fatal("Remove should reject a name containing a path separator")
		}
	})

	t.Run("refuses a library entry that is a file, not a skill directory", func(t *testing.T) {
		lib := t.TempDir()
		if err := os.WriteFile(filepath.Join(lib, "golang"), []byte("not a skill dir"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := Remove(lib, []string{"golang"}); err == nil {
			t.Fatal("Remove should refuse a non-directory library entry")
		}
		if _, err := os.Lstat(filepath.Join(lib, "golang")); err != nil {
			t.Fatal("the file must be left alone when Remove refuses it")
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
