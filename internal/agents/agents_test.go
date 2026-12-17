package agents

import (
	"reflect"
	"testing"
)

func TestCanonicalRegistry(t *testing.T) {
	for _, stored := range [][]string{nil, {"codex"}, {"claude"}, {"kimi"}, {"claude", "codex", "kimi"}} {
		got, err := Enabled(stored)
		if err != nil || !reflect.DeepEqual(got, []Kind{Codex}) {
			t.Errorf("Enabled(%v) = %v, %v", stored, got, err)
		}
	}
	if _, err := Enabled([]string{"unknown"}); err == nil {
		t.Error("accepted an unknown client")
	}
}

func TestCanonicalSelection(t *testing.T) {
	for _, selection := range []string{"all", "codex"} {
		kinds, err := Selection(selection)
		if err != nil || !reflect.DeepEqual(kinds, []Kind{Codex}) {
			t.Fatalf("Selection(%s) = %v, %v", selection, kinds, err)
		}
		got, err := Managed(kinds)
		if err != nil || !reflect.DeepEqual(got, []string{"AGENTS.md", "AGENTS.override.md", ".agents"}) {
			t.Fatalf("Managed(%v) = %v, %v", kinds, got, err)
		}
	}
	if _, err := Selection("claude"); err == nil {
		t.Error("accepted a retired agent")
	}
}
