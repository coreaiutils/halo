package skills

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLoadRules(t *testing.T) {
	t.Run("missing file is not an error", func(t *testing.T) {
		got, err := LoadRules(filepath.Join(t.TempDir(), "skills-rules.json"))
		if err != nil || got != nil {
			t.Fatalf("LoadRules = %v,%v, want nil,nil", got, err)
		}
	})

	t.Run("malformed JSON errors", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "skills-rules.json")
		if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadRules(path); err == nil {
			t.Fatal("LoadRules should error on malformed JSON")
		}
	})

	t.Run("parses rules", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "skills-rules.json")
		content := `{"rules":[{"match":"go.mod","skills":["golang"]},{"match":"*.sql","contains":"postgres","skills":["postgres"]}]}`
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := LoadRules(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Rules) != 2 {
			t.Fatalf("LoadRules returned %d rules, want 2", len(got.Rules))
		}
		if got.Rules[0].Match != "go.mod" || got.Rules[0].Skills[0] != "golang" {
			t.Fatalf("rule[0] = %+v", got.Rules[0])
		}
		if got.Rules[1].Contains != "postgres" {
			t.Fatalf("rule[1] = %+v", got.Rules[1])
		}
		if got.HideMode() != HideOff {
			t.Fatalf("HideMode = %q, want %q", got.HideMode(), HideOff)
		}
	})

	t.Run("parses name-only hide mode", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "skills-rules.json")
		if err := os.WriteFile(path, []byte(`{"hide":"name-only","rules":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := LoadRules(path)
		if err != nil {
			t.Fatal(err)
		}
		if got.HideMode() != HideNameOnly {
			t.Fatalf("HideMode = %q, want %q", got.HideMode(), HideNameOnly)
		}
	})

	t.Run("unknown hide mode errors", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "skills-rules.json")
		if err := os.WriteFile(path, []byte(`{"hide":"hidden","rules":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadRules(path); err == nil {
			t.Fatal("LoadRules should reject an unknown hide mode")
		}
	})
}
