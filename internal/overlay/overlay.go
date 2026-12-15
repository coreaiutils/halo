// Package overlay validates and indexes a repository's ordered context stores.
package overlay

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/alexrios/halo/internal/registry"
)

const (
	Block  = "block"
	Append = "append"
)

type File struct {
	Paths []string
	Dir   bool
}

type Index map[string]File

// Read returns a per-open snapshot. Preserve all content except boundary newlines.
func (f File) Read() ([]byte, error) {
	var out []byte
	for i, path := range f.Paths {
		b, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			out = append(bytes.TrimRight(out, "\r\n"), '\n', '\n')
			b = bytes.TrimLeft(b, "\r\n")
		}
		out = append(out, b...)
	}
	return out, nil
}

func Canonical(path string) (string, error) {
	if path == "" {
		return "", errors.New("empty store path")
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func overlaps(a, b string) bool {
	ab, errAB := filepath.Rel(a, b)
	ba, errBA := filepath.Rel(b, a)
	return (errAB == nil && filepath.IsLocal(ab)) || (errBA == nil && filepath.IsLocal(ba))
}

// Build freezes membership until remount. File contents are read from the
// original paths on demand. Single-store mounts retain their live routing.
func Build(e registry.Entry) (Index, error) {
	if e.Policy() != Block && e.Policy() != Append {
		return nil, fmt.Errorf("unknown conflict policy %q", e.Policy())
	}
	roots := e.StorePaths()
	if !slices.Contains(roots, e.Store) {
		return nil, errors.New("the repository store must remain associated")
	}
	if len(roots) == 1 {
		return nil, nil
	}
	index := Index{}
	repo, err := Canonical(e.RealPath)
	if err != nil {
		return nil, err
	}
	reserved := []string{repo, e.Mount}
	if mount, err := Canonical(e.Mount); err == nil {
		reserved = append(reserved, mount)
	}
	for _, root := range roots {
		path, err := Canonical(root)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(path)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("store %s is not a directory", path)
		}
		for _, other := range reserved {
			if otherInfo, err := os.Stat(other); overlaps(path, other) || (err == nil && os.SameFile(info, otherInfo)) {
				return nil, fmt.Errorf("store %s overlaps %s", path, other)
			}
		}
		reserved = append(reserved, path)
		err = filepath.WalkDir(path, func(p string, d fs.DirEntry, err error) error {
			if err != nil || p == path {
				return err
			}
			if !d.IsDir() && !d.Type().IsRegular() {
				return fmt.Errorf("multi-store contexts require regular files or directories: %s", p)
			}
			rel, err := filepath.Rel(path, p)
			if err != nil {
				return err
			}
			f := index[rel]
			f.Paths = append(f.Paths, p)
			f.Dir = f.Dir || d.IsDir()
			index[rel] = f
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	var conflicts []string
	for rel, f := range index {
		if len(f.Paths) < 2 {
			continue
		}
		if f.Dir {
			allDirs := true
			for _, p := range f.Paths {
				info, err := os.Lstat(p)
				if err != nil {
					return nil, err
				}
				allDirs = allDirs && info.IsDir()
			}
			if allDirs {
				continue
			}
		} else if e.Policy() == Append && strings.EqualFold(filepath.Ext(rel), ".md") {
			continue
		}
		conflicts = append(conflicts, fmt.Sprintf("%s: %s", rel, strings.Join(f.Paths, ", ")))
	}
	slices.Sort(conflicts)
	if len(conflicts) > 0 {
		return nil, fmt.Errorf("store conflicts:\n%s", strings.Join(conflicts, "\n"))
	}
	return index, nil
}
