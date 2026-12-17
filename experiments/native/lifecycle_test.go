//go:build nativeprobe && (darwin || linux) && cgo

package native

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/alexrios/halo/internal/skills"
)

const sessionID = "b32ebde4-f60c-4d43-9a39-86a1e64ae13b"

type capture struct {
	*probe
	client     string
	mu         sync.Mutex
	requests   []string
	compacting atomic.Bool
}

func record(t *testing.T) *capture {
	c := &capture{probe: fixture(t), client: "codex"}
	c.providerAt(t, httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			t.Error(err)
			http.Error(w, "read", 400)
			return
		}
		if strings.HasSuffix(r.URL.Path, "/responses") {
			c.mu.Lock()
			c.requests = append(c.requests, string(data))
			c.mu.Unlock()
		}
		step := "done"
		if c.compacting.Load() {
			step = "compact"
		}
		if bytes.Contains(data, []byte("READ_NESTED")) && !bytes.Contains(data, []byte("nested_call")) {
			step = "nested"
		}
		if bytes.Contains(data, []byte("WRITE_MANAGED")) && !bytes.Contains(data, []byte("managed_call")) {
			step = "managed"
		}
		if bytes.Contains(data, []byte("TEST_SHELL")) && !bytes.Contains(data, []byte("shell_call")) {
			if !bytes.Contains(data, []byte("ordinary_call")) {
				step = "ordinary"
			} else {
				step = "shell"
			}
		}
		if bytes.Contains(data, []byte("WRITE_CODE")) && !bytes.Contains(data, []byte("write_call")) {
			step = "write"
		}
		if bytes.Contains(data, []byte("TEST_PROJECT_TOOL")) && !bytes.Contains(data, []byte("projecttool_call")) {
			step = "projecttool"
		}
		if bytes.Contains(data, []byte("READ_SKILL_NOW")) && !bytes.Contains(data, []byte("skill_call")) {
			step = "skill"
		}
		codexReply(w, step)
	})))
	return c
}

func (c *capture) find(marker string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, s := range c.requests {
		if strings.Contains(s, marker) && strings.Contains(s, c.repo) {
			return s
		}
	}
	return ""
}

func (c *capture) args(tid, msg string) []string {
	args := append([]string{"exec", "resume", "-m", "gpt-5.4"}, c.provider...)
	return append(args, tid, msg)
}

func (c *capture) turn(t *testing.T, tid, msg string, first bool) string {
	t.Helper()
	if !first {
		c.contextDir = ""
		must(t, c.restore(tid))
	}
	cmd := c.command(t, c.client, c.args(tid, msg)...)
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s: %v", msg, err)
	}
	s := c.find(msg)
	if s == "" {
		t.Fatal("missing turn", msg)
	}
	t.Log(msg, markers(s))
	return s
}

func markers(s string) []string {
	var out []string
	for _, m := range []string{"PROJECT_CANARY", "UPDATED_CANARY", description, "NEW_DESCRIPTION", "NESTED_CANARY", "GLOBAL_CANARY", "FILTER_SHOWN", "FILTER_HIDDEN", "hidden-canary", "TURN_ONE", "TURN_TWO", "TURN_THREE", "COMPACT_RESULT"} {
		if n := strings.Count(s, m); n > 0 {
			out = append(out, fmt.Sprintf("%s=%d", m, n))
		}
	}
	return out
}

func require(t *testing.T, s string, expected ...string) {
	t.Helper()
	for _, m := range expected {
		if !strings.Contains(s, m) {
			t.Errorf("missing %s", m)
		}
	}
}

func (c *capture) filtered(t *testing.T) {
	t.Helper()
	dir := c.home + "/." + c.client + "/skills"
	for name, desc := range map[string]string{"shown-canary": "FILTER_SHOWN", "hidden-canary": "FILTER_HIDDEN"} {
		must(t, write(dir+"/"+name+"/SKILL.md", fmt.Appendf(nil, "---\nname: %s\ndescription: %s\n---\nbody", name, desc)))
	}
	must(t, write(c.repo+"/go.mod", []byte("module example.com/probe\n")))
	all, err := skills.Discover(dir)
	must(t, err)
	selected, err := skills.Select(c.repo, []skills.Rule{{Match: "go.mod", Skills: []string{"shown-canary"}}})
	must(t, err)
	shown, hidden := skills.Partition(all, selected)
	if len(shown) != 1 || len(hidden) != 1 {
		t.Fatal("selection")
	}
	c.provider = append(c.provider, "-c", skills.CodexConfig(shown, hidden))
}

func (c *capture) update(t *testing.T) {
	must(t, write(c.entry.Store+"/AGENTS.md", []byte("UPDATED_CANARY")))
	f := filepath.Join(c.entry.Stores[0], ".agents/skills", skill, "SKILL.md")
	b, err := os.ReadFile(f)
	must(t, err)
	must(t, write(f, bytes.ReplaceAll(b, []byte(description), []byte("NEW_DESCRIPTION"))))
}
func TestResume(t *testing.T) {
	c := record(t)
	c.filtered(t)
	tid := c.prepare(t)
	must(t, c.pin(tid))
	for i, msg := range []string{"TURN_ONE", "TURN_TWO"} {
		s := c.turn(t, tid, msg, i == 0)
		require(t, s, "PROJECT_CANARY", description, "FILTER_SHOWN", "TURN_ONE")
		if strings.Contains(s, "FILTER_HIDDEN") {
			t.Error("hidden skill advertised")
		}
	}
	c.update(t)
	// Every session retains its own projection despite upstream edits.
	s := c.turn(t, tid, "TURN_THREE", false)
	require(t, s, "PROJECT_CANARY", description)
	if strings.Contains(s, "UPDATED_CANARY") || strings.Contains(s, "NEW_DESCRIPTION") {
		t.Error("session drift")
	}
	c.compacting.Store(true)
	c.thread(t, tid)
	c.compacting.Store(false)
	s = c.turn(t, tid, "TURN_FOUR", false)
	require(t, s, "COMPACT_RESULT", "PROJECT_CANARY", description, "FILTER_SHOWN")
	if strings.Contains(s, "FILTER_HIDDEN") || strings.Contains(s, "UPDATED_CANARY") {
		t.Error("compacted context drift")
	}
	c.contextDir += "-next"
	must(t, project(c.entry, c.contextDir))
	newID := c.prepare(t)
	must(t, c.pin(newID))
	s = c.turn(t, newID, "TURN_FIVE", true)
	require(t, s, "UPDATED_CANARY", "NEW_DESCRIPTION")
	if strings.Contains(s, "PROJECT_CANARY") || strings.Contains(s, "TURN_ONE") {
		t.Error("old session present in fresh launch")
	}
	s = c.turn(t, tid, "TURN_SIX READ_SKILL_NOW", false)
	require(t, c.find(body), body)
	require(t, s, "PROJECT_CANARY", description, "COMPACT_RESULT")
	if strings.Contains(s, "NEW_DESCRIPTION") || strings.Contains(s, "UPDATED_CANARY") {
		t.Error("new session leaked into old session")
	}
}

func TestNested(t *testing.T) {
	c := record(t)
	file := "AGENTS.md"
	must(t, write(c.repo+"/src/"+file, []byte("NESTED_CANARY")))
	must(t, write(c.repo+"/src/code", []byte("NESTED_FILE_CONTENT")))
	tid := c.prepare(t)
	first := c.turn(t, tid, "READ_NESTED", true)
	require(t, first, "PROJECT_CANARY")
	if strings.Contains(first, "NESTED_CANARY") {
		t.Error("nested guidance present before read")
	}
	s := c.find("NESTED_FILE_CONTENT")
	require(t, s, "NESTED_FILE_CONTENT")
	// Compare the same shell read with a conventional on-disk AGENTS.md.
	direct := record(t)
	must(t, write(direct.repo+"/AGENTS.md", []byte("ROOT_CONTROL")))
	must(t, write(direct.repo+"/src/AGENTS.md", []byte("NESTED_CANARY")))
	must(t, write(direct.repo+"/src/code", []byte("NESTED_FILE_CONTENT")))
	args := append([]string{"exec", "--ephemeral", "-m", "gpt-5.4"}, direct.provider...)
	must(t, direct.command(t, "codex", append(args, "READ_NESTED")...).Run())
	control := direct.find("NESTED_FILE_CONTENT")
	require(t, control, "ROOT_CONTROL", "NESTED_FILE_CONTENT")
	t.Log("without Halo", markers(control))
	if strings.Contains(s, "NESTED_CANARY") != strings.Contains(control, "NESTED_CANARY") {
		t.Error("nested behavior differs from native CLI")
	}
	cmd := direct.command(t, "codex", append(args, "FROM_CHILD")...)
	cmd.Dir = direct.repo + "/src"
	must(t, cmd.Run())
	require(t, direct.find("FROM_CHILD"), "NESTED_CANARY", "ROOT_CONTROL")
	t.Log("read from root", markers(s))
}

// Compare the ordinary and experimental schemas from the installed CLI.
func TestCapability(t *testing.T) {
	p := fixture(t)
	for _, extra := range []bool{false, true} {
		dir := t.TempDir()
		args := []string{"app-server", "generate-json-schema", "--out", dir}
		if extra {
			args = append(args, "--experimental")
		}
		must(t, p.command(t, "codex", args...).Run())
		b, err := os.ReadFile(dir + "/v2/ThreadStartParams.json")
		must(t, err)
		roots := bytes.Contains(b, []byte(`"selectedCapabilityRoots"`))
		t.Logf("experimental=%t roots=%t", extra, roots)
		if extra && !roots {
			t.Fatal("no skill root support")
		}
		b, err = os.ReadFile(dir + "/ClientRequest.json")
		must(t, err)
		if !bytes.Contains(b, []byte(`"thread/inject_items"`)) {
			t.Fatal("no context injection")
		}
	}
}

// An ordinary process and an agent tool share the same namespace. This
// negative control confirms that commands can create real root files.
func TestManagedWrite(t *testing.T) {
	c := record(t)
	name := "AGENTS.md"
	if err := c.command(t, "cat", name).Run(); err == nil {
		t.Fatal("ordinary process saw context")
	}
	s := c.turn(t, c.prepare(t), "WRITE_MANAGED", true)
	require(t, s, "PROJECT_CANARY")
	require(t, c.find("managed_call"), "managed_call")
	data, err := os.ReadFile(c.repo + "/" + name)
	must(t, err)
	if strings.TrimSpace(string(data)) != "probe" {
		t.Fatal("unexpected bytes")
	}
	if got := c.git(t, "status", "--porcelain"); got != "?? AGENTS.md" {
		t.Fatalf("expected untracked AGENTS.md, got %q", got)
	}
	original, err := os.ReadFile(c.entry.Store + "/AGENTS.md")
	must(t, err)
	if string(original) != "PROJECT_CANARY" {
		t.Fatal("source changed")
	}
	t.Log("LIMIT: file in checkout, visible in git status, store unchanged")
}

// Only for this disposable fixture. Do not replace a user's permission
// profile or sandbox settings when integrating an agent launcher.
var reserved = []string{"AGENTS.md", "AGENTS.override.md", ".agents"}

func (c *capture) protect(t *testing.T) {
	t.Helper()
	c.customPermissions = true
	c.provider = append(c.provider, "-c", `default_permissions="halo"`, "-c", `permissions.halo={extends=":workspace",filesystem={":workspace_roots"={"AGENTS.md"="read","AGENTS.override.md"="read",".agents"="read"}}}`)
}

func TestProtected(t *testing.T) {
	c := record(t)
	c.protect(t)
	name := "AGENTS.md"
	tid := c.prepare(t)
	must(t, c.pin(tid))
	c.turn(t, tid, "TEST_SHELL", true)
	result := c.find("shell_call")
	require(t, result, "shell_call")
	ordinary, err := os.ReadFile(c.repo + "/ordinary.txt")
	if err != nil || string(ordinary) != "halo" {
		t.Error("ordinary edit failed")
	}
	if _, err := os.Stat(c.repo + "/" + name); !os.IsNotExist(err) {
		t.Error("shell created managed path")
	}
	// Check a child process doing an atomic save and creating directories.
	path := c.repo + "/exercise.sh"
	must(t, write(path, []byte(`#!/bin/sh
printf running > before.txt
for file in AGENTS.md AGENTS.override.md; do
 printf probe > save.tmp
 mv -f save.tmp "$file"
done
mkdir .agents
printf complete > after.txt
`)))
	must(t, os.Chmod(path, 0700))
	c.turn(t, tid, "WRITE_CODE", false)
	if b, err := os.ReadFile(c.repo + "/agent.txt"); err != nil || strings.TrimSpace(string(b)) != "halo" {
		t.Error("client code write failed")
	}
	c.turn(t, tid, "TEST_PROJECT_TOOL", false)
	require(t, c.find("projecttool_call"), "projecttool_call")
	if b, err := os.ReadFile(c.repo + "/after.txt"); err != nil || string(b) != "complete" {
		t.Error("child command did not finish")
	}
	for _, path := range reserved {
		if _, err := os.Lstat(c.repo + "/" + path); !os.IsNotExist(err) {
			t.Errorf("unexpected path %s", path)
		}
	}
}
