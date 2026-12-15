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

func TestEnabledIgnoresLegacyKimi(t *testing.T) {
	got, err := Enabled([]string{"claude", "kimi"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []Kind{Claude}) {
		t.Fatalf("Enabled([claude kimi]) = %v, want [claude]", got)
	}

	got, err = Enabled([]string{"kimi"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, All()) {
		t.Fatalf("Enabled([kimi]) = %v, want %v", got, All())
	}
}

func TestAllAndSelection(t *testing.T) {
	if got := All(); !reflect.DeepEqual(got, []Kind{Claude, Codex}) {
		t.Fatalf("All = %v, want [claude codex]", got)
	}
	kinds, err := Selection("all")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(kinds, All()) {
		t.Fatalf("Selection(all) = %v, want %v", kinds, All())
	}
}

func TestManagedAndProjectionsForAllAgents(t *testing.T) {
	got, err := Managed(All())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"AGENTS.md", "AGENTS.override.md", ".agents", "CLAUDE.md", ".claude"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Managed(all) = %v, want %v", got, want)
	}

	projs, err := Projections(All())
	if err != nil {
		t.Fatal(err)
	}
	wantProjs := []Projection{
		{Virtual: "CLAUDE.md", Target: "AGENTS.md"},
		{Virtual: ".claude/skills", Target: ".agents/skills"},
	}
	if !reflect.DeepEqual(projs, wantProjs) {
		t.Fatalf("Projections(all) = %v, want %v", projs, wantProjs)
	}
}

func TestMergeUsesStableOrder(t *testing.T) {
	got := Merge([]Kind{Codex}, []Kind{Claude})
	if !reflect.DeepEqual(got, []Kind{Claude, Codex}) {
		t.Fatalf("Merge = %v, want [claude codex]", got)
	}
}
