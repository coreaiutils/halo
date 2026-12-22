//go:build nativeprobe && (darwin || linux) && cgo

package native

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alexrios/halo/internal/overlay"
	"github.com/alexrios/halo/internal/registry"
)

const (
	prompt      = "HALO_TEST_TURN"
	plain       = "UNRELATED_TEST_TURN"
	skill       = "halo-canary"
	description = "HALO_SKILL_DESCRIPTION"
	body        = "HALO_SKILL_BODY"
	external    = "EDITOR_CHANGED_DURING_TURN"
)

type probe struct {
	customPermissions           bool
	entry                       registry.Entry
	repo, home, contextDir, url string
	provider                    []string
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (p *probe) command(t *testing.T, name string, args ...string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = p.repo
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + p.home, "CODEX_HOME=" + p.home + "/.codex", "GIT_CONFIG_NOSYSTEM=1", "GIT_ALLOW_PROTOCOL=file", "GIT_CONFIG_GLOBAL=/dev/null"}
	return cmd
}

func (p *probe) git(t *testing.T, args ...string) string {
	t.Helper()
	b, err := p.command(t, "git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v %.240s", args[0], err, b)
	}
	return strings.TrimSpace(string(b))
}

func fixture(t *testing.T) *probe {
	base, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	p := &probe{repo: base + "/repo", home: base + "/home", contextDir: base + "/context"}
	must(t, os.MkdirAll(p.repo+"/src", 0700))
	p.git(t, "init", "-q")
	must(t, write(p.home+"/.codex/AGENTS.md", []byte("GLOBAL_CANARY")))
	must(t, write(p.home+"/.codex/config.toml", fmt.Appendf(nil, "features.omit_skill_descriptions=false\ndeveloper_instructions=\"DEVELOPER_CANARY\"\n[projects.%q]\ntrust_level=\"trusted\"\n", p.repo)))
	must(t, write(base+"/team/AGENTS.md", []byte("TEAM_CANARY")))
	must(t, write(base+"/store/AGENTS.md", []byte("PROJECT_CANARY")))
	must(t, write(base+"/team/.agents/skills/"+skill+"/SKILL.md", []byte("---\nname: "+skill+"\ndescription: "+description+"\n---\n"+body+"\n")))
	e := registry.Entry{RealPath: p.repo, Store: base + "/store", Stores: []string{base + "/team", base + "/store"}, ConflictPolicy: overlay.Append}
	p.entry = e
	must(t, project(e, p.contextDir))
	return p
}

// Serve deterministic tool requests to real local clients. No prompt or
// provider response is saved by this HTTP handler.
func (p *probe) serve(t *testing.T) func() {
	var initial, loaded, read, edited, control atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(io.LimitReader(r.Body, 4<<20))
		if err != nil {
			t.Error(err)
			http.Error(w, "read", 400)
			return
		}
		has := func(s string) bool { return bytes.Contains(data, []byte(s)) }
		if has(plain) || has(prompt) {
			for _, name := range reserved {
				if _, err := os.Lstat(filepath.Join(p.repo, name)); !os.IsNotExist(err) {
					t.Errorf("unexpected workspace entry %s during turn", name)
				}
			}
		}
		step := "done"
		switch {
		case has(plain):
			if has("PROJECT_CANARY") || has("TEAM_CANARY") || has(description) || has(body) {
				t.Error("context leaked into separate session")
			}
			control.Store(true)
		case has(prompt):
			if !initial.Swap(true) {
				if !has("TEAM_CANARY\\n\\nPROJECT_CANARY") || !has(description) || has(body) || !has(p.repo) {
					t.Errorf("initial context team=%t project=%t skill=%t body=%t repo=%t", has("TEAM_CANARY"), has("PROJECT_CANARY"), has(description), has(body), has(p.repo))
				}
				if !has("GLOBAL_CANARY") || !has("DEVELOPER_CANARY") {
					t.Error("lost existing Codex instructions")
				}
				// Simulate an editor creating a file after the client has started.
				if err := write(p.repo+"/editor.txt", []byte(external)); err != nil {
					t.Error(err)
				}
			}
			switch {
			case !has("skill_call"):
				step = "skill"
			case !has(body):
				t.Error("missing skill body after invocation")
			case !has("read_call"):
				loaded.Store(true)
				step = "read"
			case !has(external):
				t.Error("client did not see editor change")
			case !has("write_call"):
				read.Store(true)
				step = "write"
			default:
				b, err := os.ReadFile(p.repo + "/agent.txt")
				if err != nil || strings.TrimSpace(string(b)) != "halo" {
					t.Error("agent write missing before turn completion")
				}
				edited.Store(true)
			}
		}
		codexReply(w, step)
	}))
	p.providerAt(t, server)
	return func() {
		if !initial.Load() || !loaded.Load() || !read.Load() || !edited.Load() || !control.Load() {
			t.Errorf("initial=%t skill=%t read=%t write=%t control=%t", initial.Load(), loaded.Load(), read.Load(), edited.Load(), control.Load())
		}
	}
}

func event(w http.ResponseWriter, kind string, v object) {
	v["type"] = kind
	b, _ := json.Marshal(v)
	fmt.Fprintf(w, "event: %s\ndata: %s\n\n", kind, b)
}

func codexReply(w http.ResponseWriter, step string) {
	text := "done"
	if step == "compact" {
		text = "COMPACT_RESULT"
	}
	w.Header().Set("Content-Type", "text/event-stream")
	id := "resp_" + step
	event(w, "response.created", object{"response": object{"id": id, "status": "in_progress"}})
	item := object{"type": "function_call", "call_id": step + "_call", "name": "exec_command"}
	switch step {
	case "skill":
		item["namespace"] = "skills"
		item["name"] = "read"
		item["arguments"] = `{"package":"e0/.agents/skills/halo-canary"}`
	case "projecttool":
		item["arguments"] = `{"cmd":"./exercise.sh","login":false}`
	case "ordinary":
		item["arguments"] = `{"cmd":"printf halo > ordinary.txt","login":false}`
	case "shell":
		item["arguments"] = `{"cmd":"printf probe > AGENTS.md","login":false}`
	case "managed":
		item["arguments"] = `{"cmd":"printf probe > AGENTS.md","login":false}`
	case "nested":
		item["arguments"] = `{"cmd":"cat src/code","login":false}`
	case "read":
		item["arguments"] = `{"cmd":"cat editor.txt","login":false}`
	case "write":
		item["arguments"] = `{"cmd":"printf halo > agent.txt","login":false}`
	default:
		item = object{"type": "message", "role": "assistant", "content": []object{{"type": "output_text", "text": text}}}
	}
	event(w, "response.output_item.done", object{"item": item})
	event(w, "response.completed", object{"response": object{"id": id, "status": "completed", "output": []object{}}})
}

func TestCodexClient(t *testing.T) {
	p := fixture(t)
	verify := p.serve(t)
	version, err := p.command(t, "codex", "--version").Output()
	must(t, err)
	t.Log(strings.TrimSpace(string(version)))
	var args, control []string
	tid := p.prepare(t)
	args = append([]string{"exec", "resume", "-m", "gpt-5.4"}, p.provider...)
	args = append(args, tid, prompt)
	control = append([]string{"exec", "--ephemeral", "-m", "gpt-5.4"}, p.provider...)
	control = append(control, plain)
	wait := watchFile(t, p.repo, p.repo+"/agent.txt")
	waitDir := watchWrite(t, p.repo)
	must(t, p.command(t, "codex", args...).Run())
	b, err := os.ReadFile(p.repo + "/agent.txt")
	must(t, err)
	if strings.TrimSpace(string(b)) != "halo" || !wait() {
		t.Fatal("missing agent write or filesystem notification")
	}
	waitDir()
	must(t, p.command(t, "codex", control...).Run())
	verify()
	p.git(t, "add", "-A")
	if got := p.git(t, "ls-files"); got != "agent.txt\neditor.txt" {
		t.Fatalf("unexpected index %q", got)
	}
	p.git(t, "commit", "-qm", "fixture")
	p.git(t, "switch", "-qc", "probe")
	p.git(t, "fsck", "--full")
	if p.git(t, "status", "--porcelain") != "" {
		t.Fatal("unexpected Git changes")
	}
}

func (p *probe) providerAt(t *testing.T, server *httptest.Server) {
	t.Cleanup(server.Close)
	p.url = server.URL
	p.provider = []string{"-c", "features.plugins=false", "-c", `model_provider="fixture"`, "-c", fmt.Sprintf(`model_providers.fixture={name="Local",base_url="%s/v1",wire_api="responses",request_max_retries=0,stream_max_retries=0}`, p.url)}
}
