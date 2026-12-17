//go:build nativeprobe && (darwin || linux) && cgo

package native

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	launcher "github.com/alexrios/halo/internal/native"
	"github.com/alexrios/halo/internal/registry"
)

func project(e registry.Entry, dir string) error { return launcher.Project(e, dir) }
func guidance(dir string) (string, error)        { return launcher.Guidance(dir) }

func write(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, data, 0600)
}

type object = map[string]any

// Start a local thread with a native skills root and add a user message before
// any model turn. Release the thread writer before the CLI resumes it.
func (p *probe) prepare(t *testing.T) string {
	t.Helper()
	return p.thread(t, "")
}

func (p *probe) thread(t *testing.T, compactID string) string {
	t.Helper()
	instructions, err := guidance(p.contextDir)
	must(t, err)
	cmd := p.command(t, "codex", append([]string{"app-server"}, p.provider...)...)
	in, err := cmd.StdinPipe()
	must(t, err)
	out, err := cmd.StdoutPipe()
	must(t, err)
	must(t, cmd.Start())
	defer func() {
		if cmd.ProcessState == nil {
			_ = in.Close()
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	enc, dec := json.NewEncoder(in), json.NewDecoder(out)
	call := func(id int, method string, params object) json.RawMessage {
		t.Helper()
		req := object{"method": method, "params": params, "jsonrpc": "2.0"}
		if id != 0 {
			req["id"] = id
		}
		must(t, enc.Encode(req))
		if id == 0 {
			return nil
		}
		for {
			var r struct {
				ID            int
				Method        string
				Result, Error json.RawMessage
			}
			must(t, dec.Decode(&r))
			if r.ID == 0 {
				continue
			}
			if r.Method != "" || r.ID != id || r.Error != nil {
				t.Fatalf("%s: unexpected RPC response", method)
			}
			return r.Result
		}
	}
	call(1, "initialize", object{"clientInfo": object{"name": "halo-probe", "version": "0.1.0"}, "capabilities": object{"experimentalApi": true}})
	call(0, "initialized", object{})
	if compactID != "" {
		call(2, "thread/resume", object{"threadId": compactID})
		call(3, "thread/compact/start", object{"threadId": compactID})
		for {
			var notification struct {
				Method string
				Params struct{ Turn struct{ Status string } }
			}
			must(t, dec.Decode(&notification))
			if notification.Method == "turn/completed" {
				if notification.Params.Turn.Status != "completed" {
					t.Fatalf("compaction: %s", notification.Params.Turn.Status)
				}
				break
			}
		}
		must(t, in.Close())
		must(t, cmd.Wait())
		return compactID
	}
	root := object{"id": "halo", "location": object{"type": "environment", "environmentId": "local", "path": p.contextDir}}
	params := object{"model": "gpt-5.4", "cwd": p.repo, "selectedCapabilityRoots": []object{root}}
	if !p.customPermissions {
		params["sandbox"] = "workspace-write"
	}
	data := call(2, "thread/start", params)
	var r struct {
		Thread struct{ ID string }
		Cwd    string
	}
	must(t, json.Unmarshal(data, &r))
	if r.Thread.ID == "" || r.Cwd != p.repo {
		t.Fatal("unexpected thread or working directory")
	}
	item := object{"type": "message", "role": "user", "content": []object{{"type": "input_text", "text": "Project instructions for " + p.repo + "\n\n" + instructions}}}
	call(3, "thread/inject_items", object{"threadId": r.Thread.ID, "items": []object{item}})
	must(t, in.Close())
	must(t, cmd.Wait())
	return r.Thread.ID
}
