//go:build nativeprobe && darwin && cgo

package native

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/alexrios/halo/internal/registry"
	"golang.org/x/sys/unix"
)

func TestProjection(t *testing.T) {
	root := t.TempDir()
	e := registry.Entry{RealPath: t.TempDir(), Store: root + "/store"}
	must(t, write(e.Store+"/AGENTS.md", []byte("default")))
	must(t, write(e.Store+"/AGENTS.override.md", []byte("override")))
	must(t, write(e.Store+"/CLAUDE.md", []byte("claude")))
	must(t, write(e.Store+"/.claude/settings.json", []byte("{}")))
	must(t, write(e.Store+"/.agents/skills/a/SKILL.md", []byte("canonical")))
	must(t, write(e.Store+"/.claude/skills/a/SKILL.md", []byte("explicit")))
	dir := root + "/projection"
	must(t, project(e, dir))
	got, err := guidance(dir)
	must(t, err)
	if got != "override" {
		t.Fatal(got)
	}
	for path, want := range map[string]string{"AGENTS.md": "default", ".agents/skills/a/SKILL.md": "canonical"} {
		b, err := os.ReadFile(filepath.Join(dir, path))
		must(t, err)
		if string(b) != want {
			t.Fatal(path)
		}
	}
	for _, name := range []string{"CLAUDE.md", ".claude"} {
		if _, err := os.Lstat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("unexpected noncanonical entry %s", name)
		}
	}
	must(t, os.Symlink("AGENTS.md", e.Store+"/link"))
	if err := project(e, root+"/bad"); err == nil {
		t.Fatal("unexpected symlink")
	}
}

func checkFile(t *testing.T, r *os.Root, path, want string) {
	t.Helper()
	b, err := r.ReadFile(path)
	if want == "" {
		if !os.IsNotExist(err) {
			t.Fatalf("%s should be absent", path)
		}
		return
	}
	must(t, err)
	if string(b) != want {
		t.Fatalf("%s got %q want %q", path, b, want)
	}
}

// Independent handles to the original root model editor and agent operations.
// TestClients covers actual processes. Here the first read precedes any wait.
func TestWorkspace(t *testing.T) {
	p := fixture(t)
	editor, err := os.OpenRoot(p.repo)
	must(t, err)
	defer editor.Close()
	agent, err := os.OpenRoot(p.repo)
	must(t, err)
	defer agent.Close()
	for _, dir := range []string{".", "src"} {
		for _, actor := range []string{"editor", "agent"} {
			src, dst := editor, agent
			if actor == "agent" {
				src, dst = agent, editor
			}
			for _, op := range []string{"write", "create", "remove", "rename", "atomic"} {
				t.Run(dir+"/"+actor+"/"+op, func(t *testing.T) {
					path := filepath.Join(dir, actor+"-"+op)
					target := path
					if op == "rename" {
						target += ".moved"
					}
					if op != "create" {
						must(t, src.WriteFile(path, []byte("old"), 0600))
						checkFile(t, dst, path, "old")
					} else {
						checkFile(t, dst, path, "")
					}
					if op == "atomic" {
						must(t, src.WriteFile(path+".save", []byte("new"), 0600))
					}
					wait := watchFile(t, p.repo, filepath.Join(p.repo, target))
					var checkWrite func()
					if op == "write" {
						checkWrite = watchWrite(t, filepath.Join(p.repo, path))
					}
					want := "new"
					switch op {
					case "write", "create":
						must(t, src.WriteFile(path, []byte("new"), 0600))
					case "remove":
						must(t, src.Remove(path))
						want = ""
					case "rename":
						must(t, src.Rename(path, target))
						want = "old"
					case "atomic":
						must(t, src.Rename(path+".save", path))
					}
					checkFile(t, dst, target, want)
					if op == "rename" {
						checkFile(t, dst, path, "")
					}
					if op == "atomic" {
						checkFile(t, dst, path+".save", "")
					}
					entries, err := os.ReadDir(filepath.Join(dst.Name(), dir))
					must(t, err)
					found := slices.ContainsFunc(entries, func(d os.DirEntry) bool { return d.Name() == filepath.Base(target) })
					if found != (want != "") {
						t.Fatal("stale directory listing")
					}
					if checkWrite != nil {
						checkWrite()
					}
					if !wait() {
						t.Fatal("no FSEvents notification")
					}
				})
			}
		}
	}
	for i := range 100 {
		if i%2 == 1 {
			editor, agent = agent, editor
		}
		data := fmt.Sprintf("%03d", i)
		if i%4 < 2 {
			must(t, editor.WriteFile("rapid", []byte(data), 0600))
		} else {
			must(t, editor.WriteFile("tmp", []byte(data), 0600))
			must(t, editor.Rename("tmp", "rapid"))
		}
		checkFile(t, agent, "rapid", data)
	}
}

func watchWrite(t *testing.T, path string) func() {
	t.Helper()
	k, err := unix.Kqueue()
	must(t, err)
	t.Cleanup(func() { unix.Close(k) })
	fd, err := unix.Open(path, unix.O_EVTONLY, 0)
	must(t, err)
	t.Cleanup(func() { unix.Close(fd) })
	ev := unix.Kevent_t{Ident: uint64(fd), Filter: unix.EVFILT_VNODE, Flags: unix.EV_ADD | unix.EV_CLEAR, Fflags: unix.NOTE_WRITE}
	_, err = unix.Kevent(k, []unix.Kevent_t{ev}, nil, nil)
	must(t, err)
	return func() {
		events := make([]unix.Kevent_t, 1)
		n, err := unix.Kevent(k, nil, events, &unix.Timespec{Sec: 2})
		must(t, err)
		if n != 1 || events[0].Fflags&unix.NOTE_WRITE == 0 {
			t.Fatal("no NOTE_WRITE")
		}
	}
}

func TestScan(t *testing.T) {
	p := fixture(t)
	for i := range 100 {
		dir := fmt.Sprintf("%s/src/d%03d", p.repo, i)
		must(t, os.Mkdir(dir, 0700))
		for j := range 100 {
			must(t, os.WriteFile(fmt.Sprintf("%s/f%03d", dir, j), []byte("original"), 0600))
		}
	}
	p.git(t, "add", "src")
	must(t, os.WriteFile(p.repo+"/src/d099/f099", []byte("modified"), 0600))
	var diff, reads []int64
	for range 3 {
		start := time.Now()
		if got := p.git(t, "--no-optional-locks", "diff", "--name-only", "--", "src"); got != "src/d099/f099" {
			t.Fatalf("diff %.100s", got)
		}
		diff = append(diff, time.Since(start).Milliseconds())
		start = time.Now()
		for i := range 100 {
			b, err := os.ReadFile(fmt.Sprintf("%s/src/d%03d/f000", p.repo, i))
			must(t, err)
			if string(b) != "original" {
				t.Fatal("unexpected data")
			}
		}
		reads = append(reads, time.Since(start).Milliseconds())
	}
	t.Logf("10k diff ms=%v, 100 reads ms=%v", diff, reads)
}
