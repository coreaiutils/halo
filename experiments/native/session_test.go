//go:build nativeprobe && (darwin || linux) && cgo

package native

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	launcher "github.com/alexrios/halo/internal/native"
	"github.com/alexrios/halo/internal/registry"
)

// Only synthetic homes are used. Bind one private projection to one
// repository, client and thread. No age-based deletion in this experiment.
type binding struct{ Repository, Client, ID, Folder, Digest string }

func (c *capture) recordPath(id string) string {
	return filepath.Join(c.home, "sessions", fmt.Sprintf("%x.json", sha256.Sum256([]byte(c.client+"\x00"+id))))
}

func (c *capture) pin(id string) error {
	sum, err := launcher.Digest(c.contextDir)
	if err != nil {
		return err
	}
	data, err := json.Marshal(binding{c.repo, c.client, id, filepath.Base(c.contextDir), sum})
	if err != nil {
		return err
	}
	path := c.recordPath(id)
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	return errors.Join(err, f.Close())
}

func (c *capture) restore(id string) error {
	data, err := os.ReadFile(c.recordPath(id))
	if err != nil {
		return err
	}
	var b binding
	if err := json.Unmarshal(data, &b); err != nil {
		return err
	}
	if b.Repository != c.repo || b.Client != c.client || b.ID != id || !filepath.IsLocal(b.Folder) || filepath.Base(b.Folder) != b.Folder || b.Folder == "." {
		return errors.New("wrong session")
	}
	path := filepath.Join(filepath.Dir(c.home), b.Folder)
	sum, err := launcher.Digest(path)
	if err != nil {
		return err
	}
	if sum != b.Digest {
		return errors.New("session context changed")
	}
	c.contextDir = path
	return nil
}

func TestBinding(t *testing.T) {
	p := fixture(t)
	c := &capture{probe: p, client: "codex"}
	must(t, c.pin(sessionID))
	if err := c.pin(sessionID); !os.IsExist(err) {
		t.Fatalf("rebound session: %v", err)
	}
	if err := project(p.entry, p.contextDir); !os.IsExist(err) {
		t.Fatalf("overwrote projection: %v", err)
	}
	dir := c.contextDir
	c.contextDir = ""
	must(t, c.restore(sessionID))
	if c.contextDir != dir {
		t.Fatal("session path")
	}
	if c.restore("unmanaged") == nil {
		t.Fatal("adopted unmanaged thread")
	}
	c.client = "other"
	if c.restore(sessionID) == nil {
		t.Fatal("cross-client resume")
	}
	c.client = "codex"
	repo := c.repo
	c.repo += "-other"
	if c.restore(sessionID) == nil {
		t.Fatal("cross-repo resume")
	}
	c.repo = repo
	must(t, write(dir+"/unexpected", []byte("changed")))
	if c.restore(sessionID) == nil {
		t.Fatal("accepted altered projection")
	}
	must(t, os.RemoveAll(dir))
	if c.restore(sessionID) == nil {
		t.Fatal("accepted missing projection")
	}
	must(t, os.Remove(c.recordPath(sessionID)))
	if c.restore(sessionID) == nil {
		t.Fatal("accepted forgotten session")
	}
	if _, err := os.Stat(p.entry.Store + "/AGENTS.md"); err != nil {
		t.Fatal(err)
	}
}

func TestSkillAssets(t *testing.T) {
	base := t.TempDir()
	e := registry.Entry{RealPath: t.TempDir(), Store: base + "/store"}
	rel := "/skills/tool/scripts/print"
	path := e.Store + "/.agents" + rel
	must(t, write(path, []byte("#!/bin/sh\nprintf asset")))
	must(t, os.Chmod(path, 0700))
	must(t, write(path+".txt", []byte("reference")))
	dir := base + "/context"
	must(t, project(e, dir))
	{
		name := ".agents"
		asset := dir + "/" + name + rel
		cmd := exec.Command(asset)
		cmd.Env = []string{"PATH=/bin:/usr/bin"}
		data, err := cmd.Output()
		must(t, err)
		if string(data) != "asset" {
			t.Fatal("asset output")
		}
		info, err := os.Stat(asset + ".txt")
		must(t, err)
		if info.Mode().Perm() != 0400 {
			t.Fatal("unsafe asset mode")
		}
	}
}
