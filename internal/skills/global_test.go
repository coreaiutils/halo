package skills

import (
	"path/filepath"
	"testing"
)

func TestGlobalRoundTrip(t *testing.T) {
	t.Run("missing file is not an error", func(t *testing.T) {
		got, err := LoadGlobal(filepath.Join(t.TempDir(), "skills-global.json"))
		if err != nil || got != nil {
			t.Fatalf("LoadGlobal = %v,%v, want nil,nil", got, err)
		}
	})

	t.Run("save then load round-trips", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "nested", "skills-global.json")
		want := []string{"de-slop", "doc-coauthoring", "skill-creator"}
		if err := SaveGlobal(path, want); err != nil {
			t.Fatal(err)
		}
		got, err := LoadGlobal(path)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != len(want) {
			t.Fatalf("LoadGlobal = %v, want %v", got, want)
		}
		for i := range want {
			if got[i] != want[i] {
				t.Fatalf("LoadGlobal = %v, want %v", got, want)
			}
		}
	})
}
