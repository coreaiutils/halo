package agents

import (
	"reflect"
	"testing"
)

func TestEnabledLegacyDefaultsToClaude(t *testing.T) {
	got, err := Enabled(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []Kind{Claude}) {
		t.Fatalf("Enabled(nil) = %v, want [claude]", got)
	}
}

func TestAllAndSelection(t *testing.T) {
	if got := All(); !reflect.DeepEqual(got, []Kind{Claude, Codex, Kimi}) {
		t.Fatalf("All = %v, want [claude codex kimi]", got)
	}
	kinds, err := Selection("all")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(kinds, All()) {
		t.Fatalf("Selection(all) = %v, want %v", kinds, All())
	}
}

func TestManagedForAllAgents(t *testing.T) {
	got, err := Managed(All())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"CLAUDE.md", ".claude", "AGENTS.md", "AGENTS.override.md", ".agents", ".kimi"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Managed(all) = %v, want %v", got, want)
	}
}

func TestMergeUsesStableOrder(t *testing.T) {
	got := Merge([]Kind{Codex, Kimi}, []Kind{Claude})
	if !reflect.DeepEqual(got, []Kind{Claude, Codex, Kimi}) {
		t.Fatalf("Merge = %v, want [claude codex kimi]", got)
	}
}
