package overlay_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alexrios/halo/internal/overlay"
	"github.com/alexrios/halo/internal/registry"
)

func multiFixture(t *testing.T) registry.Entry {
	t.Helper()
	roots := []string{t.TempDir(), t.TempDir(), t.TempDir()}
	for i, name := range []string{"one", "two", "three"} {
		dir := filepath.Join(roots[i], ".agents", "skills", name)
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
		for _, path := range []string{filepath.Join(roots[i], "AGENTS.md"), filepath.Join(dir, "SKILL.md")} {
			if err := os.WriteFile(path, []byte(name+"\n"), 0644); err != nil {
				t.Fatal(err)
			}
		}
	}
	return registry.Entry{ID: "multi", RealPath: t.TempDir(), Store: roots[0], Stores: roots, ConflictPolicy: "append"}
}

func TestMultiValidation(t *testing.T) {
	e := multiFixture(t)
	e.ConflictPolicy = ""
	_, err := overlay.Build(e)
	if err == nil {
		t.Fatal("expected block")
	}
	for _, path := range e.Stores {
		if !strings.Contains(err.Error(), filepath.Join(path, "AGENTS.md")) {
			t.Fatal(err)
		}
	}
	e.ConflictPolicy = "append"
	e.Stores[0], e.Stores[2] = e.Stores[2], e.Stores[0]
	idx, err := overlay.Build(e)
	if err != nil {
		t.Fatal(err)
	}
	b, err := idx["AGENTS.md"].Read()
	if err != nil || string(b) != "three\n\ntwo\n\none\n" {
		t.Fatal(string(b), err)
	}
	for _, bad := range []string{e.Store, e.RealPath, filepath.Join(e.Store, ".agents"), filepath.Join(t.TempDir(), "missing")} {
		invalid := e
		invalid.Stores = append(e.StorePaths(), bad)
		if _, err := overlay.Build(invalid); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	for _, name := range []string{"settings.json", "mixed.md"} {
		if err := os.WriteFile(filepath.Join(e.Store, name), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(e.Stores[1], "settings.json"), nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(e.Stores[1], "mixed.md"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := overlay.Build(e); err == nil || !strings.Contains(err.Error(), "settings.json") || !strings.Contains(err.Error(), "mixed.md") {
		t.Fatal(err)
	}
}

func TestMultiStoreLinks(t *testing.T) {
	e := multiFixture(t)
	if err := os.Symlink(e.Store, filepath.Join(e.Stores[1], "alias")); err != nil {
		t.Fatal(err)
	}
	if _, err := overlay.Build(e); err == nil || !strings.Contains(err.Error(), "alias") {
		t.Fatal(err)
	}
}
