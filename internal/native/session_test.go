package native

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/alexrios/halo/internal/registry"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func fixture(t *testing.T) (string, registry.Entry) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	e := registry.Entry{RealPath: dir + "/repo", Store: dir + "/store"}
	must(t, os.Mkdir(e.RealPath, 0700))
	must(t, os.MkdirAll(e.Store+"/.agents/skills/s", 0700))
	must(t, os.WriteFile(e.Store+"/.agents/skills/s/SKILL.md", []byte("skill"), 0600))
	must(t, os.WriteFile(e.Store+"/AGENTS.md", []byte("original"), 0600))
	must(t, os.Mkdir(dir+"/home", 0700))
	return dir + "/home", e
}

// The tagged integration suite also exercises the real App Server.
func fakeCodex(t *testing.T, home string) {
	t.Helper()
	const script = `#!/bin/sh
if [ "$2" = generate-json-schema ]; then
  mkdir "$5/v2"
  echo '{}' > "$5/v2/ThreadInjectItemsParams.json"
  echo '{"properties":{"selectedCapabilityRoots":{}}}' > "$5/v2/ThreadStartParams.json"
  exit
fi
read -r init
echo '{"id":1,"result":{}}'
read -r notify
read -r start
printf '{"id":2,"result":{"cwd":"%s","thread":{"id":"00000000-0000-0000-0000-%012d"}}}\n' "$PWD" "$$"
read -r inject
echo '{"id":3,"result":{}}'
`
	must(t, os.WriteFile(home+"/codex", []byte(script), 0700))
	t.Setenv("PATH", home+":/bin:/usr/bin")
}

func TestSession(t *testing.T) {
	home, e := fixture(t)
	fakeCodex(t, home)
	base, err := sessionBase(home, e)
	must(t, err)
	must(t, os.Mkdir(e.Store+"/.claude", 0700))
	must(t, os.WriteFile(e.Store+"/.claude/settings.json", []byte("{}"), 0600))
	id, dir, err := openSession(base, e, "", nil)
	must(t, err)
	for file, want := range map[string]os.FileMode{base: 0700, base + "/" + id + ".json": 0600, dir: 0700, dir + "/AGENTS.md": 0400, dir + "/.agents/skills/s/SKILL.md": 0400} {
		got, err := os.Stat(file)
		must(t, err)
		if got.Mode().Perm() != want {
			t.Fatalf("%s: permissions %o", file, got.Mode().Perm())
		}
	}
	if _, err := os.Lstat(dir + "/.claude/settings.json"); !os.IsNotExist(err) {
		t.Fatal("projected client settings")
	}
	must(t, os.WriteFile(e.Store+"/AGENTS.md", []byte("updated"), 0600))
	next, fresh, err := openSession(base, e, "", nil)
	must(t, err)
	if next == id || fresh == dir {
		t.Fatal("new session reused the snapshot")
	}
	must(t, os.Rename(e.Store, e.Store+".offline"))
	got, restored, err := openSession(base, e, id, nil)
	must(t, err)
	if got != id || restored != dir {
		t.Fatal("lost session")
	}
	for path, want := range map[string]string{dir: "original", fresh: "updated"} {
		b, err := os.ReadFile(path + "/AGENTS.md")
		must(t, err)
		if string(b) != want {
			t.Fatal("unexpected guidance")
		}
	}
	reject := func(entry registry.Entry, key string) {
		t.Helper()
		if _, _, err := openSession(base, entry, key, nil); err == nil {
			t.Fatalf("accepted invalid session %q", key)
		}
	}
	reject(e, "../"+id)
	reject(e, "00000000-0000-0000-0000-000000000000")
	other := e
	other.RealPath += "-other"
	reject(other, id)
	must(t, os.WriteFile(dir+"/unexpected", nil, 0600))
	reject(e, id)
	must(t, os.Rename(fresh, fresh+".moved"))
	must(t, os.Symlink(fresh+".moved", fresh))
	reject(e, next)
}

func TestRefuseUnsafeInputs(t *testing.T) {
	home, e := fixture(t)
	if _, err := sessionBase(e.RealPath, e); err == nil {
		t.Fatal("accepted home inside checkout")
	}
	must(t, os.Symlink(e.Store, home+"/native"))
	if _, err := sessionBase(home, e); err == nil {
		t.Fatal("accepted redirected session storage")
	}
	must(t, os.Symlink(e.Store+"/AGENTS.md", e.Store+"/AGENTS.override.md"))
	if err := Project(e, home+"/snapshot"); err == nil {
		t.Fatal("followed context symlink")
	}
	must(t, os.Symlink("missing", e.RealPath+"/AGENTS.md"))
	if err := CheckRoot(e.RealPath); err == nil {
		t.Fatal("missed broken symlink in project")
	}
	for _, arg := range []string{"--cd=/tmp", "-C/tmp", "--ephemeral", "--last", "resume", "fork", "--remote"} {
		if validateArgs([]string{arg}) == nil {
			t.Errorf("accepted %s", arg)
		}
	}
}

func TestCodexWithoutNativeSkills(t *testing.T) {
	home, e := fixture(t)
	base, err := sessionBase(home, e)
	must(t, err)
	const script = `#!/bin/sh
test "$2" = generate-json-schema || exit 90
mkdir "$5/v2"
echo '{"properties":{}}' > "$5/v2/ThreadStartParams.json"
`
	must(t, os.WriteFile(home+"/codex", []byte(script), 0700))
	t.Setenv("PATH", home+":/bin:/usr/bin")
	if _, _, err := openSession(base, e, "", nil); err == nil || !strings.Contains(err.Error(), "selectedCapabilityRoots") {
		t.Fatalf("incompatible schema: %v", err)
	}
	for _, dir := range []string{base, e.RealPath} {
		entries, err := os.ReadDir(dir)
		must(t, err)
		if len(entries) != 0 {
			t.Fatalf("failed setup left files in %s", dir)
		}
	}
}

func TestCodexErrorsKeepTheirCause(t *testing.T) {
	const schema = `#!/bin/sh
if [ "$2" = generate-json-schema ]; then
  mkdir "$5/v2"
  echo '{}' > "$5/v2/ThreadInjectItemsParams.json"
  echo '{"properties":{"selectedCapabilityRoots":{}}}' > "$5/v2/ThreadStartParams.json"
  exit
fi
`
	for name, tt := range map[string]struct {
		script string
		want   []string
	}{
		"rpc error": {schema + `echo "stderr detail" >&2
read -r init
echo '{"id":1,"error":{"code":-32600,"message":"bad config"}}'
`, []string{"-32600", "bad config", "stderr detail"}},
		"early exit":        {schema + "echo 'stderr detail' >&2\nexit 3\n", []string{"initialize", "stderr detail"}},
		"incomplete schema": {"#!/bin/sh\necho 'stderr detail' >&2\n", []string{"ThreadStartParams.json", "stderr detail"}},
		"schema failure":    {"#!/bin/sh\necho 'stderr detail' >&2\nexit 3\n", []string{"schema", "exit status 3", "stderr detail"}},
	} {
		t.Run(name, func(t *testing.T) {
			home, e := fixture(t)
			base, err := sessionBase(home, e)
			must(t, err)
			must(t, os.WriteFile(home+"/codex", []byte(tt.script), 0700))
			t.Setenv("PATH", home+":/bin:/usr/bin")
			_, _, err = openSession(base, e, "", nil)
			if err == nil {
				t.Fatal("expected an error")
			}
			for _, want := range tt.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("missing %q in %q", want, err)
				}
			}
		})
	}
}

func TestStderrTailIsBounded(t *testing.T) {
	var got tail
	for range 3 {
		if n, err := got.Write([]byte(strings.Repeat("x", tailLimit))); n != tailLimit || err != nil {
			t.Fatalf("Write = %d, %v", n, err)
		}
	}
	_, _ = got.Write([]byte("end"))
	if len(got.b) != tailLimit || !strings.HasSuffix(string(got.b), "xend") {
		t.Fatalf("kept %d bytes", len(got.b))
	}
}

func TestHeldStderrDoesNotBlock(t *testing.T) {
	cmd := exec.Command("sh", "-c", "sleep 30 & echo detail >&2")
	stderr := captureStderr(cmd)
	start := time.Now()
	if err := exitError(cmd.Run()); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 15*time.Second || !strings.Contains(string(stderr.b), "detail") {
		t.Fatalf("blocked for %s, stderr %q", time.Since(start), stderr.b)
	}
}
