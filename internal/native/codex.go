package native

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type object = map[string]any

// tail keeps the last tailLimit bytes written to it.
type tail struct{ b []byte }

const tailLimit = 4 << 10

func (t *tail) Write(p []byte) (int, error) {
	t.b = append(t.b, p...)
	if n := len(t.b) - tailLimit; n > 0 {
		t.b = append(t.b[:0], t.b[n:]...)
	}
	return len(p), nil
}

// wrap adds the captured stderr to a command's error.
func (t *tail) wrap(err error) error {
	if text := strings.TrimSpace(string(t.b)); err != nil && text != "" {
		return fmt.Errorf("%w\nCodex stderr:\n%s", err, text)
	}
	return err
}

// captureStderr keeps the end of cmd's stderr. The delay stops a surviving
// grandchild that holds the pipe from blocking Wait.
func captureStderr(cmd *exec.Cmd) *tail {
	t := &tail{}
	cmd.Stderr = t
	cmd.WaitDelay = 2 * time.Second
	return t
}

// exitError drops ErrWaitDelay, which reports a held pipe after a clean exit.
func exitError(err error) error {
	if errors.Is(err, exec.ErrWaitDelay) {
		return nil
	}
	return err
}

// CheckCodex probes the local App Server schema without opening a thread.
// Older servers can silently ignore unknown parameters.
func CheckCodex(ctx context.Context, base string) (err error) {
	dir, err := os.MkdirTemp(base, "schema-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	cmd := exec.CommandContext(ctx, "codex", "app-server", "generate-json-schema", "--experimental", "--out", dir)
	cmd.Dir = dir
	stderr := captureStderr(cmd)
	defer func() { err = stderr.wrap(err) }()
	if err := exitError(cmd.Run()); err != nil {
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		return fmt.Errorf("reading Codex App Server schema: %w", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "v2", "ThreadStartParams.json"))
	if err != nil {
		return err
	}
	var schema struct{ Properties object }
	if json.Unmarshal(b, &schema) != nil || schema.Properties["selectedCapabilityRoots"] == nil {
		return fmt.Errorf("installed Codex lacks selectedCapabilityRoots. Update Codex for native context")
	}
	if _, err := os.Stat(filepath.Join(dir, "v2", "ThreadInjectItemsParams.json")); err != nil {
		return fmt.Errorf("cannot verify thread/inject_items. Check the installed Codex version: %w", err)
	}
	return nil
}

type rpc struct {
	in  *json.Encoder
	out *json.Decoder
}

func (r rpc) call(id int, method string, params object, result any) error {
	req := object{"jsonrpc": "2.0", "method": method, "params": params}
	if id != 0 {
		req["id"] = id
	}
	if err := r.in.Encode(req); err != nil {
		return fmt.Errorf("%s: %w", method, err)
	}
	if id == 0 {
		return nil
	}
	for {
		var reply struct {
			ID     *int
			Method string
			Error  *struct {
				Code    int
				Message string
			}
			Result json.RawMessage
		}
		if err := r.out.Decode(&reply); err != nil {
			return fmt.Errorf("%s: %w", method, err)
		}
		if reply.ID == nil && reply.Method != "" {
			continue
		}
		if reply.Method != "" || reply.ID == nil || *reply.ID != id {
			return fmt.Errorf("%s: unexpected App Server response", method)
		}
		if reply.Error != nil {
			return fmt.Errorf("%s: Codex RPC error %d: %s", method, reply.Error.Code, reply.Error.Message)
		}
		if len(reply.Result) == 0 {
			return fmt.Errorf("%s: missing result", method)
		}
		if result != nil {
			return json.Unmarshal(reply.Result, result)
		}
		return nil
	}
}

// Seed only a new thread. Resumes must not inject a second copy of the
// instructions. Keep agent credentials, model and permission policy intact.
func startCodex(repo, dir string, skillFlags []string) (_ string, err error) {
	text, err := Guidance(dir)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := CheckCodex(ctx, filepath.Dir(dir)); err != nil {
		return "", err
	}
	cmd := exec.CommandContext(ctx, "codex", append([]string{"app-server"}, skillFlags...)...)
	cmd.Dir = repo
	in, err := cmd.StdinPipe()
	if err != nil {
		return "", err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	stderr := captureStderr(cmd)
	defer func() { err = stderr.wrap(err) }()
	if err := cmd.Start(); err != nil {
		return "", err
	}
	defer func() {
		if cmd.ProcessState == nil {
			cancel()
			_ = in.Close()
			_ = cmd.Wait()
		}
	}()
	r := rpc{json.NewEncoder(in), json.NewDecoder(out)}
	if err := r.call(1, "initialize", object{"clientInfo": object{"name": "halo", "version": Version()}, "capabilities": object{"experimentalApi": true}}, nil); err != nil {
		return "", err
	}
	if err := r.call(0, "initialized", object{}, nil); err != nil {
		return "", err
	}
	root := object{"id": "halo", "location": object{"type": "environment", "environmentId": "local", "path": dir}}
	var result struct {
		Thread struct{ ID string }
		Cwd    string
	}
	if err := r.call(2, "thread/start", object{"cwd": repo, "selectedCapabilityRoots": []object{root}}, &result); err != nil {
		return "", err
	}
	id := result.Thread.ID
	if !validID(id) || result.Cwd != repo {
		return "", fmt.Errorf("unexpected Codex thread or working directory")
	}
	item := object{"type": "message", "role": "user", "content": []object{{"type": "input_text", "text": "Project instructions for " + repo + "\n\n" + text}}}
	if err := r.call(3, "thread/inject_items", object{"threadId": id, "items": []object{item}}, nil); err != nil {
		return "", err
	}
	if err := in.Close(); err != nil {
		return "", err
	}
	// The CLI needs the App Server to release its thread writer first.
	if _, err := io.Copy(io.Discard, out); err != nil {
		return "", err
	}
	if err := exitError(cmd.Wait()); err != nil {
		return "", fmt.Errorf("closing Codex App Server: %w", err)
	}
	return id, nil
}
