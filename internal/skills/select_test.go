package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSelect(t *testing.T) {
	t.Run("no rules selects nothing", func(t *testing.T) {
		repo := t.TempDir()
		got, err := Select(repo, nil)
		if err != nil || got != nil {
			t.Fatalf("Select = %v,%v, want nil,nil", got, err)
		}
	})

	t.Run("basename match fires anywhere in the tree", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "nested", "go.mod"), "module x")
		rules := []Rule{{Match: "go.mod", Skills: []string{"golang"}}}
		got, err := Select(repo, rules)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != "golang" {
			t.Fatalf("Select = %v, want [golang]", got)
		}
	})

	t.Run("anchored pattern only matches at that path", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "other", "data.sql"), "select 1")
		writeFile(t, filepath.Join(repo, "sub", "keep.sql"), "select 1")
		rules := []Rule{{Match: "sub/*.sql", Skills: []string{"postgres"}}}
		got, err := Select(repo, rules)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != "postgres" {
			t.Fatalf("Select = %v, want [postgres]", got)
		}
	})

	t.Run("anchored pattern does not fire when only the basename matches elsewhere", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "other", "keep.sql"), "select 1")
		rules := []Rule{{Match: "sub/*.sql", Skills: []string{"postgres"}}}
		got, err := Select(repo, rules)
		if err != nil {
			t.Fatal(err)
		}
		if got != nil {
			t.Fatalf("Select = %v, want nil", got)
		}
	})

	t.Run("contains filters out a match whose content lacks the substring", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "docker-compose.yml"), "services:\n  redis:\n    image: redis\n")
		rules := []Rule{{Match: "docker-compose.yml", Contains: "postgres", Skills: []string{"postgres"}}}
		got, err := Select(repo, rules)
		if err != nil {
			t.Fatal(err)
		}
		if got != nil {
			t.Fatalf("Select = %v, want nil (no postgres in file)", got)
		}
	})

	t.Run("contains fires when the matched file holds the substring", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "docker-compose.yml"), "services:\n  db:\n    image: postgres:16\n")
		rules := []Rule{{Match: "docker-compose.yml", Contains: "postgres", Skills: []string{"postgres"}}}
		got, err := Select(repo, rules)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != "postgres" {
			t.Fatalf("Select = %v, want [postgres]", got)
		}
	})

	t.Run("dedups skills across firing rules, preserving first-seen order", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "go.mod"), "module x")
		writeFile(t, filepath.Join(repo, "schema.sql"), "select 1")
		rules := []Rule{
			{Match: "go.mod", Skills: []string{"golang", "postgres"}},
			{Match: "*.sql", Skills: []string{"postgres", "mysql"}},
		}
		got, err := Select(repo, rules)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"golang", "postgres", "mysql"}
		if len(got) != len(want) {
			t.Fatalf("Select = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("Select = %v, want %v", got, want)
			}
		}
	})

	t.Run("an invalid match pattern is an error, not a silent non-match", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "go.mod"), "module x")
		rules := []Rule{{Match: "[", Skills: []string{"golang"}}}
		if _, err := Select(repo, rules); err == nil {
			t.Fatal("Select should error on a malformed glob pattern")
		}
	})

	t.Run("a leading ** matches at any depth, including the root", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "schema.sql"), "select 1")
		writeFile(t, filepath.Join(repo, "db", "migrations", "init.sql"), "select 1")
		rules := []Rule{{Match: "**/*.sql", Skills: []string{"postgres"}}}
		got, err := Select(repo, rules)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != "postgres" {
			t.Fatalf("Select = %v, want [postgres]", got)
		}
	})

	t.Run("a mid-pattern ** matches zero or more segments between anchors", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "db", "seed.sql"), "select 1")
		writeFile(t, filepath.Join(repo, "db", "migrations", "0001", "up.sql"), "select 1")
		writeFile(t, filepath.Join(repo, "other", "seed.sql"), "select 1")
		rules := []Rule{{Match: "db/**/*.sql", Skills: []string{"postgres"}}}
		got, err := Select(repo, rules)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0] != "postgres" {
			t.Fatalf("Select = %v, want [postgres] (matches under db/, not other/)", got)
		}
	})
}

func TestExplain(t *testing.T) {
	t.Run("reports the rules that fired, not a flat skill list", func(t *testing.T) {
		repo := t.TempDir()
		writeFile(t, filepath.Join(repo, "go.mod"), "module x")
		rules := []Rule{
			{Match: "go.mod", Skills: []string{"golang"}},
			{Match: "*.sql", Skills: []string{"postgres"}},
		}
		got, err := Explain(repo, rules)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || got[0].Match != "go.mod" {
			t.Fatalf("Explain = %+v, want only the go.mod rule", got)
		}
	})

	t.Run("no rules fire on an empty repo", func(t *testing.T) {
		got, err := Explain(t.TempDir(), []Rule{{Match: "go.mod", Skills: []string{"golang"}}})
		if err != nil || got != nil {
			t.Fatalf("Explain = %v,%v, want nil,nil", got, err)
		}
	})
}
