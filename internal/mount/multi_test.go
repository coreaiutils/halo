package mount

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/alexrios/halo/internal/overlay"
	"github.com/alexrios/halo/internal/registry"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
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
	return registry.Entry{ID: "multi", RealPath: t.TempDir(), Mount: t.TempDir(), Store: roots[0], Stores: roots, ConflictPolicy: "append"}
}

func TestMultiReadAndWrite(t *testing.T) {
	e := multiFixture(t)
	root, err := newUnion(e, []string{"AGENTS.md", ".agents", ".claude"}, []Projection{{"CLAUDE.md", "AGENTS.md"}, {".claude/skills", ".agents/skills"}})
	if err != nil {
		t.Fatal(err)
	}
	fs.NewNodeFS(root, &fs.Options{})
	ctx := t.Context()
	want := "one\n\ntwo\n\nthree\n"
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		var out fuse.EntryOut
		child, errno := root.Lookup(ctx, name, &out)
		if errno != 0 || int(out.Size) != len(want) || out.Mode&0222 != 0 {
			t.Fatalf("%s: %v %+v", name, errno, out)
		}
		n := child.Operations().(*node)
		handle, _, errno := n.Open(ctx, syscall.O_RDONLY)
		if errno != 0 {
			t.Fatal(errno)
		}
		result, errno := handle.(fs.FileReader).Read(ctx, make([]byte, 128), 0)
		if errno != 0 {
			t.Fatal(errno)
		}
		data, _ := result.Bytes(nil)
		if string(data) != want {
			t.Fatalf("%s: %q", name, data)
		}
	}
	for _, rel := range []string{".agents/skills", ".claude/skills"} {
		n := &node{root: root.root, rel: rel}
		stream, errno := n.Readdir(ctx)
		if errno != 0 {
			t.Fatal(errno)
		}
		names := map[string]bool{}
		for stream.HasNext() {
			d, errno := stream.Next()
			if errno != 0 {
				t.Fatal(errno)
			}
			names[d.Name] = true
		}
		stream.Close()
		if !names["one"] || !names["two"] || !names["three"] {
			t.Fatal(names)
		}
		if _, _, _, errno := n.Create(ctx, "extra", 0, 0644, &fuse.EntryOut{}); errno != syscall.EROFS {
			t.Fatal(errno)
		}
		if _, errno := n.Mkdir(ctx, "extra", 0755, &fuse.EntryOut{}); errno != syscall.EROFS {
			t.Fatal(errno)
		}
		if errno := n.Rmdir(ctx, "one"); errno != syscall.EROFS {
			t.Fatal(errno)
		}
	}
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md", ".claude/skills/two/SKILL.md", ".agents/skills/three/SKILL.md"} {
		n := &node{root: root.root, rel: rel}
		if _, _, errno := n.Open(ctx, syscall.O_TRUNC|syscall.O_RDWR); errno != syscall.EROFS {
			t.Fatal(errno)
		}
		if errno := n.Setattr(ctx, nil, &fuse.SetAttrIn{}, &fuse.AttrOut{}); errno != syscall.EROFS {
			t.Fatal(errno)
		}
		if errno := root.Unlink(ctx, rel); errno != syscall.EROFS {
			t.Fatal(errno)
		}
		if errno := root.Rename(ctx, rel, root, "tmp", 0); errno != syscall.EROFS {
			t.Fatal(errno)
		}
		if errno := root.Rename(ctx, "tmp", root, rel, 0); errno != syscall.EROFS {
			t.Fatal(errno)
		}
	}
	if _, errno := root.Symlink(ctx, e.Store, "escape", &fuse.EntryOut{}); errno != syscall.EROFS {
		t.Fatal(errno)
	}
	_, h, _, errno := root.Create(ctx, "code.go", syscall.O_RDWR, 0644, &fuse.EntryOut{})
	if errno != 0 {
		t.Fatal(errno)
	}
	defer h.(fs.FileReleaser).Release(ctx)
	if _, errno := h.(fs.FileWriter).Write(ctx, []byte("package main"), 0); errno != 0 {
		t.Fatal(errno)
	}
	if b, err := os.ReadFile(filepath.Join(e.RealPath, "code.go")); err != nil || string(b) != "package main" {
		t.Fatal(err, string(b))
	}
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
	for _, bad := range []string{e.Store, e.RealPath, e.Mount, filepath.Join(e.Store, ".agents"), filepath.Join(t.TempDir(), "missing")} {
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

func TestMultiStoreFUSE(t *testing.T) {
	if os.Getenv("HALO_TEST_FUSE") != "1" {
		t.Skip("set HALO_TEST_FUSE=1 on a FUSE host")
	}
	e := multiFixture(t)
	server, err := Mount(e, []string{"AGENTS.md", ".agents"}, []Projection{{"CLAUDE.md", "AGENTS.md"}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Unmount(); err != nil {
			t.Error(err)
		}
	})
	for _, rel := range []string{"AGENTS.md", "CLAUDE.md"} {
		path := filepath.Join(e.Mount, rel)
		if b, err := os.ReadFile(path); err != nil || string(b) != "one\n\ntwo\n\nthree\n" {
			t.Fatalf("%s: %q %v", rel, b, err)
		}
		if err := os.WriteFile(path, []byte("changed"), 0644); err == nil {
			t.Fatal("writable context", rel)
		}
	}
	if err := os.WriteFile(filepath.Join(e.Mount, "code.go"), []byte("package main"), 0644); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(e.RealPath, "code.go")); err != nil || string(b) != "package main" {
		t.Fatal(err, string(b))
	}
}
