package mount

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/alexrios/halo/internal/overlay"
	"github.com/alexrios/halo/internal/registry"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

// Compose aliases after resolving physical files across all stores.
func newUnion(e registry.Entry, managed []string, projections []Projection) (*node, error) {
	idx, err := overlay.Build(e)
	if err != nil {
		return nil, err
	}
	n := NewRoot(e.RealPath, e.Store, managed, projections).(*node)
	if idx == nil {
		return n, nil
	}
	r := n.root
	r.index = idx
	for _, path := range e.StorePaths() {
		canonical, err := overlay.Canonical(path)
		if err != nil {
			return nil, err
		}
		r.stores = append(r.stores, canonical)
	}
	r.projections = nil
	for _, p := range projections {
		if _, ok := idx[p.Virtual]; ok {
			continue
		}
		if _, ok := idx[p.Target]; !ok {
			continue
		}
		if parent := filepath.Dir(p.Virtual); parent != "." {
			if _, ok := idx[parent]; !ok {
				idx[parent] = overlay.File{Dir: true, Paths: []string{e.Store}}
			}
		}
		for rel, f := range idx {
			if rel == p.Target || strings.HasPrefix(rel, p.Target+"/") {
				idx[p.Virtual+strings.TrimPrefix(rel, p.Target)] = f
			}
		}
	}
	r.children = make(map[string][]fuse.DirEntry)
	for rel, f := range idx {
		parent := filepath.Dir(rel)
		if parent == "." {
			parent = ""
		}
		mode := uint32(syscall.S_IFREG)
		if f.Dir {
			mode = syscall.S_IFDIR
		}
		r.children[parent] = append(r.children[parent], fuse.DirEntry{Name: filepath.Base(rel), Mode: mode})
	}
	return n, nil
}

func (r *uroot) protected(rel string) bool {
	if r.index == nil || rel == "" {
		return false
	}
	if _, ok := r.index[rel]; ok {
		return true
	}
	top, _, _ := strings.Cut(rel, "/")
	return slices.Contains(r.managed, top)
}

func (n *node) denyCreate(name string) bool {
	if n.root.protected(n.child(name)) {
		return true
	}
	if !n.root.protected(n.rel) {
		return false
	}
	// Allow new code in real repo directories which also contain context.
	return !n.root.writableDirectory(n.rel)
}

func (r *uroot) writableDirectory(rel string) bool {
	top, _, _ := strings.Cut(rel, "/")
	info, err := os.Lstat(filepath.Join(r.repo, rel))
	return !slices.Contains(r.managed, top) && err == nil && info.IsDir()
}

func (r *uroot) storeLink(parent, target string) bool {
	if r.index == nil {
		return false
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(r.repo, parent, target)
	}
	if resolved, err := filepath.EvalSymlinks(target); err == nil {
		target = resolved
	}
	for _, root := range r.stores {
		if withinBranch(target, root) {
			return true
		}
	}
	return false
}

func (r *uroot) attributes(rel string, attr *fuse.Attr) syscall.Errno {
	f, ok := r.index[rel]
	if !ok {
		return 0
	}
	if !f.Dir || !r.writableDirectory(rel) {
		attr.Mode &^= 0222
	}
	if !f.Dir && len(f.Paths) > 1 {
		data, err := f.Read()
		if err != nil {
			return fs.ToErrno(err)
		}
		attr.Size = uint64(len(data))
	}
	return 0
}

type markdownHandle []byte

func (data markdownHandle) Read(_ context.Context, dest []byte, off int64) (fuse.ReadResult, syscall.Errno) {
	if off < 0 {
		return nil, syscall.EINVAL
	}
	if off >= int64(len(data)) {
		return fuse.ReadResultData(nil), 0
	}
	return fuse.ReadResultData(data[off:][:min(len(dest), len(data)-int(off))]), 0
}

func (n *node) multiEntries() (fs.DirStream, syscall.Errno) {
	entries := slices.Clone(n.root.children[n.rel])
	dir := filepath.Join(n.root.repo, n.rel)
	info, err := os.Lstat(dir)
	if os.IsNotExist(err) || (err == nil && !info.IsDir()) {
		return fs.NewListDirStream(entries), 0
	}
	if err != nil {
		return nil, fs.ToErrno(err)
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		return nil, fs.ToErrno(err)
	}
	for _, d := range files {
		if _, ok := n.root.index[n.child(d.Name())]; !ok {
			entries = append(entries, fuse.DirEntry{Name: d.Name(), Mode: direntType(d)})
		}
	}
	return fs.NewListDirStream(entries), 0
}
