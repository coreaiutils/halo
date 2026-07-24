package skills

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestLastOpRoundTrip(t *testing.T) {
	t.Run("missing file is not an error", func(t *testing.T) {
		got, err := LoadLastOp(filepath.Join(t.TempDir(), "skills-lastop.json"))
		if err != nil || got != nil {
			t.Fatalf("LoadLastOp = %v,%v, want nil,nil", got, err)
		}
	})

	t.Run("save then load round-trips", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "nested", "skills-lastop.json")
		want := LastOp{
			Op:               OpRemove,
			Names:            []string{"golang", "postgres"},
			WasGlobalByAgent: map[string][]string{"claude": {"golang"}, "codex": {"postgres"}},
		}
		if err := SaveLastOp(path, want); err != nil {
			t.Fatal(err)
		}
		got, err := LoadLastOp(path)
		if err != nil {
			t.Fatal(err)
		}
		if got == nil || !reflect.DeepEqual(*got, want) {
			t.Fatalf("LoadLastOp = %+v, want %+v", got, want)
		}
	})

	t.Run("legacy records default to Claude", func(t *testing.T) {
		op := LastOp{Op: OpRemove, Names: []string{"golang"}, WasGlobal: []string{"golang"}}
		if got := op.AgentOrClaude(); got != "claude" {
			t.Fatalf("AgentOrClaude = %q, want claude", got)
		}
		if got := op.GlobalMemberships()["claude"]; !reflect.DeepEqual(got, []string{"golang"}) {
			t.Fatalf("legacy memberships = %v, want [golang]", got)
		}
	})

	t.Run("a later save overwrites the earlier record", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "skills-lastop.json")
		if err := SaveLastOp(path, LastOp{Op: OpMigrate, Names: []string{"golang"}}); err != nil {
			t.Fatal(err)
		}
		want := LastOp{Op: OpGlobalAdd, Names: []string{"postgres"}}
		if err := SaveLastOp(path, want); err != nil {
			t.Fatal(err)
		}
		got, err := LoadLastOp(path)
		if err != nil {
			t.Fatal(err)
		}
		if got == nil || !reflect.DeepEqual(*got, want) {
			t.Fatalf("LoadLastOp = %+v, want %+v", got, want)
		}
	})

	t.Run("clear removes the record", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "skills-lastop.json")
		if err := SaveLastOp(path, LastOp{Op: OpMigrate, Names: []string{"golang"}}); err != nil {
			t.Fatal(err)
		}
		if err := ClearLastOp(path); err != nil {
			t.Fatal(err)
		}
		got, err := LoadLastOp(path)
		if err != nil || got != nil {
			t.Fatalf("LoadLastOp after clear = %v,%v, want nil,nil", got, err)
		}
	})

	t.Run("clearing a missing record is not an error", func(t *testing.T) {
		if err := ClearLastOp(filepath.Join(t.TempDir(), "skills-lastop.json")); err != nil {
			t.Fatal(err)
		}
	})
}

func TestDiff(t *testing.T) {
	tests := []struct {
		name          string
		current, next []string
		want          []string
	}{
		{"all new", nil, []string{"a", "b"}, []string{"a", "b"}},
		{"none new", []string{"a", "b"}, []string{"a", "b"}, nil},
		{"some new", []string{"a"}, []string{"a", "b"}, []string{"b"}},
		{"empty next", []string{"a"}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Diff(tt.current, tt.next)
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("Diff(%v, %v) = %v, want %v", tt.current, tt.next, got, tt.want)
			}
		})
	}
}
