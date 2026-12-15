package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alexrios/halo/internal/registry"
)

func TestMultiStoreCLI(t *testing.T) {
	t.Setenv("HALO_HOME", t.TempDir())
	shared := repoDir(t)
	if err := os.WriteFile(filepath.Join(shared, "AGENTS.md"), []byte("shared"), 0644); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		repo := repoDir(t)
		t.Chdir(repo)
		e := registry.Entry{ID: registry.ID(repo), RealPath: repo, Store: t.TempDir(), Mount: t.TempDir()}
		if err := os.WriteFile(filepath.Join(e.Store, "AGENTS.md"), []byte("local"), 0644); err != nil {
			t.Fatal(err)
		}
		if err := registry.Update(func(r *registry.Registry) error { r.Put(e); return nil }); err != nil {
			t.Fatal(err)
		}
		check := func(policy string, paths ...string) {
			t.Helper()
			ctx, err := load()
			if err != nil {
				t.Fatal(err)
			}
			if ctx.entry.Policy() != policy || !slices.Equal(ctx.entry.StorePaths(), paths) {
				t.Fatalf("%+v", ctx.entry)
			}
		}
		add := StoreAddCmd{Path: shared}
		if err := add.Run(); err == nil || !strings.Contains(err.Error(), "AGENTS.md") {
			t.Fatal(err)
		}
		check("block", e.Store)
		if err := (StorePolicyCmd{Policy: "append"}).Run(); err != nil {
			t.Fatal(err)
		}
		if err := add.Run(); err != nil {
			t.Fatal(err)
		}
		if err := (StoreReorderCmd{Numbers: []int{2, 1}}).Run(); err != nil {
			t.Fatal(err)
		}
		if err := (StorePolicyCmd{Policy: "block"}).Run(); err == nil {
			t.Fatal("conflict accepted")
		}
		check("append", shared, e.Store)
		if err := (&RunCmd{Lite: true, Command: "true"}).Run(); err == nil || !strings.Contains(err.Error(), "require FUSE") {
			t.Fatal(err)
		}
		// A conflict introduced after configuration must abort the launcher,
		// even when the user did not pass --fuse-only.
		for _, root := range []string{shared, e.Store} {
			if err := os.WriteFile(filepath.Join(root, "settings.json"), nil, 0644); err != nil {
				t.Fatal(err)
			}
		}
		if err := (&RunCmd{Command: "true"}).Run(); err == nil || !strings.Contains(err.Error(), "multiple stores require FUSE") {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(shared, "settings.json")); err != nil {
			t.Fatal(err)
		}
		if err := (StoreRemoveCmd{Number: 2}).Run(); err == nil {
			t.Fatal("removed primary")
		}
	}
	if err := (StoreRemoveCmd{Number: 1}).Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(shared, "AGENTS.md")); err != nil {
		t.Fatal(err)
	}
	reg, err := registry.Load()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, e := range reg.List() {
		if slices.Contains(e.StorePaths(), shared) {
			count++
		}
	}
	if count != 1 {
		t.Fatal(count)
	}
}
