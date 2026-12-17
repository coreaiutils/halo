package registry

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// ID must be stable for a path and must not collide for distinct repos that
// happen to share a basename — otherwise two repos would share one store.
func TestID(t *testing.T) {
	const path = "/home/a/myrepo"
	first, second := ID(path), ID(path)
	if first != second {
		t.Fatal("ID must be stable for the same path")
	}
	if ID("/home/a/myrepo") == ID("/home/b/myrepo") {
		t.Fatal("distinct repos with the same basename must not collide")
	}
}

// List returns entries sorted by RealPath so command output is deterministic.
func TestListSorted(t *testing.T) {
	r := &Registry{Entries: map[string]Entry{}}
	for _, p := range []string{"/c", "/a", "/b"} {
		r.Put(Entry{ID: ID(p), RealPath: p})
	}
	got := r.List()
	want := []string{"/a", "/b", "/c"}
	if len(got) != len(want) {
		t.Fatalf("got %d entries, want %d", len(got), len(want))
	}
	for i, e := range got {
		if e.RealPath != want[i] {
			t.Fatalf("List()[%d].RealPath = %q, want %q", i, e.RealPath, want[i])
		}
	}
}

// Update must persist its mutation: a fresh Load after Update sees the entry,
// proving the locked read-modify-write actually wrote through to disk.
func TestUpdatePersists(t *testing.T) {
	t.Setenv("HALO_HOME", t.TempDir())

	const real = "/home/a/myrepo"
	id := ID(real)
	if err := Update(func(r *Registry) error {
		r.Put(Entry{ID: id, RealPath: real, Store: "/s"})
		return nil
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	r, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	got, ok := r.Entries[id]
	if !ok {
		t.Fatalf("entry %q not persisted across reload", id)
	}
	if got.RealPath != real || got.Store != "/s" {
		t.Fatalf("entry mismatch after reload: %+v", got)
	}
}

// Save must leave behind a single, valid JSON registry file (no stray temp).
func TestSaveProducesValidJSON(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HALO_HOME", home)

	r := &Registry{Entries: map[string]Entry{}}
	r.Put(Entry{ID: ID("/x"), RealPath: "/x"})
	if err := r.Save(); err != nil {
		t.Fatalf("Save: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(home, "registry.json"))
	if err != nil {
		t.Fatalf("read registry.json: %v", err)
	}
	var back Registry
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatalf("registry.json is not valid JSON: %v", err)
	}
	if _, ok := back.Entries[ID("/x")]; !ok {
		t.Fatalf("saved JSON missing expected entry")
	}

	// No orphaned temp files should remain after a successful Save.
	matches, _ := filepath.Glob(filepath.Join(home, "registry-*.json.tmp"))
	if len(matches) != 0 {
		t.Fatalf("leftover temp files: %v", matches)
	}
}

func TestLegacyRegistry(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HALO_HOME", home)
	data := `{"entries":{"old":{"id":"old","real_path":"/r","mount":"/obsolete","store":"/s","stores":["/team","/s"],"conflict_policy":"append","agents":["codex"]}}}`
	path := filepath.Join(home, "registry.json")
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	reg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := reg.ByRealPath("/r")
	if !ok || e.ID != "old" || e.Store != "/s" || e.Policy() != "append" || !slices.Equal(e.StorePaths(), []string{"/team", "/s"}) || !slices.Equal(e.Agents, []string{"codex"}) {
		t.Fatalf("lost registration: %+v", e)
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != data {
		t.Fatal("reading the legacy registry changed its contents")
	}
	if err := reg.Save(); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || bytes.Contains(b, []byte(`"mount"`)) {
		t.Fatalf("unexpected registry after save: %s (%v)", b, err)
	}
}
