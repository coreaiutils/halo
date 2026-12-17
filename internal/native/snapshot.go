// Package native launches agents in the original repository with external context.
package native

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexrios/halo/internal/agents"
	"github.com/alexrios/halo/internal/overlay"
	"github.com/alexrios/halo/internal/registry"
)

// Only the context is projected. Never enumerate or copy the project.
func Project(e registry.Entry, dir string) error {
	index, err := overlay.Build(e)
	if err != nil {
		return err
	}
	// Reserve a fresh private path for this conversation. In-place updates
	// can pair older guidance in history with newer skills on disk.
	if err := os.Mkdir(dir, 0700); err != nil {
		return err
	}
	complete := false
	defer func() {
		if !complete {
			_ = os.RemoveAll(dir)
		}
	}()
	for rel, f := range index {
		if f.Dir {
			continue
		}
		switch {
		case rel == agents.CanonicalGuidance, rel == "AGENTS.override.md",
			strings.HasPrefix(rel, ".agents/skills/"):
		default:
			continue
		}
		data, err := f.Read()
		if err != nil {
			return err
		}
		mode := os.FileMode(0400)
		if len(f.Paths) == 1 && strings.Contains(rel, "/skills/") {
			info, err := os.Lstat(f.Paths[0])
			if err != nil {
				return err
			}
			mode |= info.Mode() & 0100
		}
		path := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		out, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL, mode)
		if err != nil {
			return err
		}
		_, err = out.Write(data)
		closeErr := out.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	complete = true
	return nil
}

func Guidance(dir string) (string, error) {
	for _, file := range []string{"AGENTS.override.md", agents.CanonicalGuidance} {
		b, err := os.ReadFile(filepath.Join(dir, file))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return "", err
		}
		if s := strings.TrimSpace(string(b)); s != "" {
			return s, nil
		}
	}
	return "", fmt.Errorf("missing project instructions")
}

func Digest(dir string) (string, error) {
	h := sha256.New()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("non-regular entry: %s", d.Name())
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%q %o %x\n", rel, info.Mode().Perm(), sha256.Sum256(b))
		return nil
	})
	return fmt.Sprintf("%x", h.Sum(nil)), err
}
