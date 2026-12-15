// Package mount provides the union FUSE filesystem that presents a repository
// merged with its AI-context store, plus the mount/umount lifecycle.
//
// The default union has two backing branches. Multiple stores form a
// read-only context index over the writable repository.
//
//	repo  — the real repository (read/write passthrough)
//	store — the AI-context store holding canonical context files (AGENTS.md, .agents/)
//
// Resolution of an EXISTING path prefers the store, then active virtual
// projections into the store (e.g. CLAUDE.md -> AGENTS.md, .claude/skills ->
// .agents/skills), then the repo. Creation of a NEW entry is path-preserving:
// it lands in whichever branch already owns the parent directory, preferring
// the repo at shared directories (e.g. the root) except for managed names.
package mount

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/alexrios/halo/internal/overlay"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
	"golang.org/x/sys/unix"
)

// Projection maps a virtual mount-relative path (slash-separated, e.g.
// "CLAUDE.md" or ".claude/skills") to a canonical store-relative path (e.g.
// "AGENTS.md" or ".agents/skills"). A projection is active when the virtual
// path does not physically exist in the store and the target path does.
type Projection struct {
	Virtual string
	Target  string
}

// uroot holds the two backing branch roots shared by every node in the mount.
type uroot struct {
	index       overlay.Index
	children    map[string][]fuse.DirEntry
	stores      []string
	repo        string
	store       string
	managed     []string
	projections []Projection
}

// projectionActive reports whether p should be synthesized: its virtual path
// must not be shadowed by a real store entry, and its canonical target must
// exist in the store.
func (r *uroot) projectionActive(p Projection) bool {
	if _, err := os.Lstat(filepath.Join(r.store, filepath.FromSlash(p.Virtual))); err == nil {
		return false
	}
	_, err := os.Lstat(filepath.Join(r.store, filepath.FromSlash(p.Target)))
	return err == nil
}

// mapProjected translates a mount-relative path through active projections.
// exact is true when rel is the projection root itself (e.g. "CLAUDE.md" or
// ".claude/skills"), false when it is a descendant inside a projected dir.
func (r *uroot) mapProjected(rel string) (storeRel string, exact, ok bool) {
	norm := filepath.ToSlash(rel)
	for _, p := range r.projections {
		if !r.projectionActive(p) {
			continue
		}
		if norm == p.Virtual {
			return filepath.FromSlash(p.Target), true, true
		}
		if rest, found := strings.CutPrefix(norm, p.Virtual+"/"); found {
			return filepath.Join(filepath.FromSlash(p.Target), filepath.FromSlash(rest)), false, true
		}
	}
	return "", false, false
}

// isVirtualDir reports whether rel is a synthetic intermediate parent directory
// required by an active projection (e.g. ".claude" when ".claude/skills" is
// active and store/.claude does not exist physically).
func (r *uroot) isVirtualDir(rel string) bool {
	if rel == "" {
		return false
	}
	if _, err := os.Lstat(filepath.Join(r.store, rel)); err == nil {
		return false
	}
	prefix := filepath.ToSlash(rel) + "/"
	for _, p := range r.projections {
		if r.projectionActive(p) && strings.HasPrefix(p.Virtual, prefix) {
			return true
		}
	}
	return false
}

// virtualChildren returns synthetic direct child entries that active
// projections contribute under parentRel.
func (r *uroot) virtualChildren(parentRel string) []fuse.DirEntry {
	var out []fuse.DirEntry
	seen := map[string]bool{}
	parentNorm := filepath.ToSlash(parentRel)

	for _, p := range r.projections {
		if !r.projectionActive(p) {
			continue
		}
		var rest string
		if parentNorm == "" {
			rest = p.Virtual
		} else {
			var found bool
			rest, found = strings.CutPrefix(p.Virtual, parentNorm+"/")
			if !found {
				continue
			}
		}
		name, after, hasSlash := strings.Cut(rest, "/")
		if name == "" || seen[name] {
			continue
		}
		seen[name] = true
		var mode uint32
		if hasSlash || after != "" {
			mode = syscall.S_IFDIR
		} else {
			fi, err := os.Lstat(filepath.Join(r.store, filepath.FromSlash(p.Target)))
			if err != nil {
				continue
			}
			mode = fileModeType(fi.Mode())
		}
		out = append(out, fuse.DirEntry{Name: name, Mode: mode})
	}
	return out
}

// resolve returns the backing absolute path for an existing rel path: physical
// store first, then active projection into the store, then repo.
func (r *uroot) resolve(rel string) (abs string, ok bool) {
	if r.index != nil {
		if f, ok := r.index[rel]; ok {
			return f.Paths[0], true
		}
		path := filepath.Join(r.repo, rel)
		_, err := os.Lstat(path)
		return path, err == nil
	}
	s := filepath.Join(r.store, rel)
	if _, err := os.Lstat(s); err == nil {
		return s, true
	}
	if targetRel, _, mapped := r.mapProjected(rel); mapped {
		ps := filepath.Join(r.store, targetRel)
		if _, err := os.Lstat(ps); err == nil {
			return ps, true
		}
	}
	p := filepath.Join(r.repo, rel)
	if _, err := os.Lstat(p); err == nil {
		return p, true
	}
	return "", false
}

// createBranch picks the branch for a NEW entry whose parent directory is
// parentRel: the repo if it owns the parent (covers the shared root), else the
// store. This is the path-preserving routing rule.
func (r *uroot) createBranch(parentRel string) string {
	p := filepath.Join(r.repo, parentRel)
	if fi, err := os.Stat(p); err == nil && fi.IsDir() {
		return r.repo
	}
	return r.store
}

// branchFor picks the branch for a NEW entry named name under parentRel.
//
// At the root an enabled agent's managed name must always land in the store, so
// a recreated managed file never escapes back into the repo; other root entries
// prefer the repo.
//
// Below the root we route to whichever branch owns the VISIBLE parent, i.e. the
// one resolve() shows (including virtual projection directories, which belong
// to the store).
func (r *uroot) branchFor(parentRel, name string) string {
	if r.index != nil {
		return r.repo
	} // context writes were rejected before routing
	if parentRel == "" {
		if slices.Contains(r.managed, name) {
			return r.store
		}
		return r.createBranch(parentRel) // shared root prefers repo
	}
	if r.isVirtualDir(parentRel) {
		return r.store
	}
	abs, ok := r.resolve(parentRel)
	if !ok {
		return r.createBranch(parentRel)
	}
	if withinBranch(abs, r.store) {
		return r.store
	}
	return r.repo
}

// resolveCreate returns the backing absolute path for creating name under
// parentRel, mapping through active projections and reporting whether the
// backing parent directory may need to be materialized (for virtual dirs).
func (r *uroot) resolveCreate(parentRel, name string) (abs string, materializeParent bool) {
	rel := filepath.Join(parentRel, name)
	if targetRel, _, ok := r.mapProjected(rel); ok {
		return filepath.Join(r.store, targetRel), false
	}
	branch := r.branchFor(parentRel, name)
	return filepath.Join(branch, rel), branch == r.store && r.isVirtualDir(parentRel)
}

// virtualDirStat synthesizes a directory Stat_t for a virtual intermediate dir
// by borrowing ownership and timestamps from the store root.
func (r *uroot) virtualDirStat(st *syscall.Stat_t) error {
	if err := syscall.Lstat(r.store, st); err != nil {
		return err
	}
	st.Mode = (st.Mode &^ syscall.S_IFMT) | syscall.S_IFDIR
	return nil
}

// node is one inode in the union, identified by its path relative to the mount
// root ("" is the root).
type node struct {
	fs.Inode
	root *uroot
	rel  string
}

// NewRoot builds the union root node for the given repo and store directories.
func NewRoot(repo, store string, managed []string, projections []Projection) fs.InodeEmbedder {
	return &node{root: &uroot{
		repo:        repo,
		store:       store,
		managed:     managed,
		projections: projections,
	}}
}

func (n *node) child(name string) string { return filepath.Join(n.rel, name) }

// Compile-time assertions for the operations we implement.
var (
	_ = (fs.NodeLookuper)((*node)(nil))
	_ = (fs.NodeReaddirer)((*node)(nil))
	_ = (fs.NodeGetattrer)((*node)(nil))
	_ = (fs.NodeSetattrer)((*node)(nil))
	_ = (fs.NodeOpener)((*node)(nil))
	_ = (fs.NodeCreater)((*node)(nil))
	_ = (fs.NodeMkdirer)((*node)(nil))
	_ = (fs.NodeUnlinker)((*node)(nil))
	_ = (fs.NodeRmdirer)((*node)(nil))
	_ = (fs.NodeRenamer)((*node)(nil))
	_ = (fs.NodeReadlinker)((*node)(nil))
	_ = (fs.NodeSymlinker)((*node)(nil))
)

func typeBits(mode uint32) uint32 { return mode & syscall.S_IFMT }

func fileModeType(m os.FileMode) uint32 {
	switch {
	case m.IsDir():
		return syscall.S_IFDIR
	case m&os.ModeSymlink != 0:
		return syscall.S_IFLNK
	default:
		return syscall.S_IFREG
	}
}

func (n *node) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	rel := n.child(name)
	var st syscall.Stat_t
	if abs, ok := n.root.resolve(rel); ok {
		if err := syscall.Lstat(abs, &st); err != nil {
			return nil, fs.ToErrno(err)
		}
	} else if n.root.isVirtualDir(rel) {
		if err := n.root.virtualDirStat(&st); err != nil {
			return nil, fs.ToErrno(err)
		}
	} else {
		return nil, syscall.ENOENT
	}
	out.Attr.FromStat(&st)
	if errno := n.root.attributes(rel, &out.Attr); errno != 0 {
		return nil, errno
	}
	child := &node{root: n.root, rel: rel}
	return n.NewInode(ctx, child, fs.StableAttr{Mode: typeBits(uint32(st.Mode))}), 0
}

func (n *node) Readdir(ctx context.Context) (fs.DirStream, syscall.Errno) {
	if n.root.index != nil {
		return n.multiEntries()
	}
	seen := map[string]bool{}
	var entries []fuse.DirEntry

	// If this directory itself is a projected path (e.g. .claude/skills ->
	// .agents/skills), list directly from the canonical store target.
	if targetRel, _, mapped := n.root.mapProjected(n.rel); mapped {
		des, err := os.ReadDir(filepath.Join(n.root.store, targetRel))
		if err != nil {
			return nil, fs.ToErrno(err)
		}
		for _, de := range des {
			entries = append(entries, fuse.DirEntry{Name: de.Name(), Mode: direntType(de)})
		}
		return fs.NewListDirStream(entries), 0
	}

	// Store first so its entries win on name collisions, matching resolve().
	for _, base := range []string{n.root.store, n.root.repo} {
		des, err := os.ReadDir(filepath.Join(base, n.rel))
		if err != nil {
			if os.IsNotExist(err) {
				continue // branch legitimately lacks this dir
			}
			// A permission/I/O error must surface, not masquerade as a partial
			// (but successful) listing.
			return nil, fs.ToErrno(err)
		}
		for _, de := range des {
			if seen[de.Name()] {
				continue
			}
			seen[de.Name()] = true
			entries = append(entries, fuse.DirEntry{Name: de.Name(), Mode: direntType(de)})
		}
	}
	for _, ve := range n.root.virtualChildren(n.rel) {
		if seen[ve.Name] {
			continue
		}
		seen[ve.Name] = true
		entries = append(entries, ve)
	}
	return fs.NewListDirStream(entries), 0
}

func direntType(de os.DirEntry) uint32 {
	return fileModeType(de.Type())
}

func (n *node) Getattr(ctx context.Context, f fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	var st syscall.Stat_t
	if abs, ok := n.root.resolve(n.rel); ok {
		if err := syscall.Lstat(abs, &st); err != nil {
			return fs.ToErrno(err)
		}
	} else if n.root.isVirtualDir(n.rel) {
		if err := n.root.virtualDirStat(&st); err != nil {
			return fs.ToErrno(err)
		}
	} else {
		return syscall.ENOENT
	}
	out.FromStat(&st)
	return n.root.attributes(n.rel, &out.Attr)
}

func (n *node) Setattr(ctx context.Context, f fs.FileHandle, in *fuse.SetAttrIn, out *fuse.AttrOut) syscall.Errno {
	if n.root.protected(n.rel) {
		return syscall.EROFS
	}
	abs, ok := n.root.resolve(n.rel)
	if !ok {
		if n.root.isVirtualDir(n.rel) {
			var st syscall.Stat_t
			if err := n.root.virtualDirStat(&st); err != nil {
				return fs.ToErrno(err)
			}
			out.FromStat(&st)
			return 0
		}
		return syscall.ENOENT
	}
	if sz, set := in.GetSize(); set {
		if err := syscall.Truncate(abs, int64(sz)); err != nil {
			return fs.ToErrno(err)
		}
	}
	if m, set := in.GetMode(); set {
		if err := syscall.Chmod(abs, m); err != nil {
			return fs.ToErrno(err)
		}
	}
	// Timestamps: apply atime/mtime together so a partial set (only one of them)
	// doesn't clobber the other; UTIME_OMIT leaves the unset side untouched.
	// AT_SYMLINK_NOFOLLOW stamps the symlink itself, never its target.
	atime, aset := in.GetATime()
	mtime, mset := in.GetMTime()
	if aset || mset {
		ts := [2]unix.Timespec{
			{Sec: 0, Nsec: utimeOmit},
			{Sec: 0, Nsec: utimeOmit},
		}
		if aset {
			ts[0] = unix.Timespec{Sec: atime.Unix(), Nsec: int64(atime.Nanosecond())}
		}
		if mset {
			ts[1] = unix.Timespec{Sec: mtime.Unix(), Nsec: int64(mtime.Nanosecond())}
		}
		if err := unix.UtimesNanoAt(unix.AT_FDCWD, abs, ts[:], unix.AT_SYMLINK_NOFOLLOW); err != nil {
			return fs.ToErrno(err)
		}
	}
	// Ownership: Lchown is symlink-safe (operates on the link, not its target).
	uid, uset := in.GetUID()
	gid, gset := in.GetGID()
	if uset || gset {
		// -1 leaves the unset id unchanged.
		cu, cg := -1, -1
		if uset {
			cu = int(uid)
		}
		if gset {
			cg = int(gid)
		}
		if err := os.Lchown(abs, cu, cg); err != nil {
			return fs.ToErrno(err)
		}
	}
	var st syscall.Stat_t
	if err := syscall.Lstat(abs, &st); err != nil {
		return fs.ToErrno(err)
	}
	out.FromStat(&st)
	return 0
}

func (n *node) Open(ctx context.Context, flags uint32) (fs.FileHandle, uint32, syscall.Errno) {
	if n.root.protected(n.rel) && flags&(syscall.O_ACCMODE|syscall.O_TRUNC|syscall.O_APPEND|syscall.O_CREAT) != 0 {
		return nil, 0, syscall.EROFS
	}
	if f, ok := n.root.index[n.rel]; ok && !f.Dir && len(f.Paths) > 1 {
		data, err := f.Read()
		if err != nil {
			return nil, 0, fs.ToErrno(err)
		}
		return markdownHandle(data), fuse.FOPEN_DIRECT_IO, 0
	}
	abs, ok := n.root.resolve(n.rel)
	if !ok {
		return nil, 0, syscall.ENOENT
	}
	fd, err := syscall.Open(abs, int(flags), 0)
	if err != nil {
		return nil, 0, fs.ToErrno(err)
	}
	return fs.NewLoopbackFile(fd), 0, 0
}

func (n *node) Create(ctx context.Context, name string, flags uint32, mode uint32, out *fuse.EntryOut) (*fs.Inode, fs.FileHandle, uint32, syscall.Errno) {
	if n.denyCreate(name) {
		return nil, nil, 0, syscall.EROFS
	}
	rel := n.child(name)
	abs, materialize := n.root.resolveCreate(n.rel, name)
	if materialize {
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, nil, 0, fs.ToErrno(err)
		}
	}
	fd, err := syscall.Open(abs, int(flags)|os.O_CREATE, mode)
	if err != nil {
		return nil, nil, 0, fs.ToErrno(err)
	}
	var st syscall.Stat_t
	if err := syscall.Fstat(fd, &st); err != nil {
		syscall.Close(fd)
		return nil, nil, 0, fs.ToErrno(err)
	}
	out.Attr.FromStat(&st)
	child := &node{root: n.root, rel: rel}
	inode := n.NewInode(ctx, child, fs.StableAttr{Mode: typeBits(uint32(st.Mode))})
	return inode, fs.NewLoopbackFile(fd), 0, 0
}

func (n *node) Mkdir(ctx context.Context, name string, mode uint32, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	if n.denyCreate(name) {
		return nil, syscall.EROFS
	}
	rel := n.child(name)
	abs, materialize := n.root.resolveCreate(n.rel, name)
	if materialize {
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, fs.ToErrno(err)
		}
	}
	if err := os.Mkdir(abs, os.FileMode(mode)); err != nil {
		return nil, fs.ToErrno(err)
	}
	var st syscall.Stat_t
	if err := syscall.Lstat(abs, &st); err != nil {
		return nil, fs.ToErrno(err)
	}
	out.Attr.FromStat(&st)
	child := &node{root: n.root, rel: rel}
	return n.NewInode(ctx, child, fs.StableAttr{Mode: typeBits(uint32(st.Mode))}), 0
}

// Unlink deletes the visible entry without an overlay whiteout. Deleting a
// virtual projection root (e.g. CLAUDE.md projected from AGENTS.md) is refused
// with EPERM so the canonical target is never removed accidentally.
func (n *node) Unlink(ctx context.Context, name string) syscall.Errno {
	if n.root.protected(n.child(name)) {
		return syscall.EROFS
	}
	rel := n.child(name)
	if _, exact, ok := n.root.mapProjected(rel); ok && exact {
		return syscall.EPERM
	}
	abs, ok := n.root.resolve(rel)
	if !ok {
		return syscall.ENOENT
	}
	return fs.ToErrno(syscall.Unlink(abs))
}

func (n *node) Rmdir(ctx context.Context, name string) syscall.Errno {
	if n.root.protected(n.child(name)) {
		return syscall.EROFS
	}
	rel := n.child(name)
	if _, exact, ok := n.root.mapProjected(rel); ok && exact {
		return syscall.EPERM
	}
	if n.root.isVirtualDir(rel) {
		return syscall.ENOTEMPTY
	}
	abs, ok := n.root.resolve(rel)
	if !ok {
		return syscall.ENOENT
	}
	return fs.ToErrno(syscall.Rmdir(abs))
}

func (n *node) Rename(ctx context.Context, name string, newParent fs.InodeEmbedder, newName string, flags uint32) syscall.Errno {
	if n.root.protected(n.child(name)) {
		return syscall.EROFS
	}
	if dst, ok := newParent.(*node); ok && dst.denyCreate(newName) {
		return syscall.EROFS
	}
	// We don't support RENAME_EXCHANGE/RENAME_NOREPLACE: their atomic semantics
	// can't be honored across the two branches, so reject any nonzero flags.
	if flags != 0 {
		return syscall.EINVAL
	}
	srcRel := n.child(name)
	if _, exact, ok := n.root.mapProjected(srcRel); ok && exact {
		return syscall.EPERM
	}
	if n.root.isVirtualDir(srcRel) {
		return syscall.EPERM
	}
	src, ok := n.root.resolve(srcRel)
	if !ok {
		return syscall.ENOENT
	}
	np, ok := newParent.(*node)
	if !ok {
		return syscall.EXDEV
	}
	dst, materialize, errno := n.root.renameDst(src, np.rel, newName)
	if errno != 0 {
		return errno
	}
	if materialize {
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return fs.ToErrno(err)
		}
	}
	return fs.ToErrno(syscall.Rename(src, dst))
}

// renameDst picks the destination path for a rename, keeping renames strictly
// inside the source's branch (no cross-branch relocation).
func (r *uroot) renameDst(src, dstParentRel, newName string) (dst string, materialize bool, errno syscall.Errno) {
	dstRel := filepath.Join(dstParentRel, newName)
	if targetRel, _, ok := r.mapProjected(dstRel); ok {
		if !withinBranch(src, r.store) {
			return "", false, syscall.EXDEV
		}
		return filepath.Join(r.store, targetRel), false, 0
	}
	var dstBranch string
	if vis, ok := r.resolve(dstRel); ok {
		if withinBranch(vis, r.store) {
			dstBranch = r.store
		} else {
			dstBranch = r.repo
		}
	} else {
		dstBranch = r.branchFor(dstParentRel, newName)
		materialize = dstBranch == r.store && r.isVirtualDir(dstParentRel)
	}
	if !withinBranch(src, dstBranch) {
		return "", false, syscall.EXDEV
	}
	return filepath.Join(dstBranch, dstRel), materialize, 0
}

func withinBranch(abs, branch string) bool {
	rel, err := filepath.Rel(branch, abs)
	return err == nil && filepath.IsLocal(rel)
}

func (n *node) Readlink(ctx context.Context) ([]byte, syscall.Errno) {
	abs, ok := n.root.resolve(n.rel)
	if !ok {
		return nil, syscall.ENOENT
	}
	target, err := os.Readlink(abs)
	if err != nil {
		return nil, fs.ToErrno(err)
	}
	if n.root.storeLink(filepath.Dir(n.rel), target) {
		return nil, syscall.EROFS
	}
	return []byte(target), 0
}

func (n *node) Symlink(ctx context.Context, target, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	if n.denyCreate(name) || n.root.storeLink(n.rel, target) {
		return nil, syscall.EROFS
	}
	rel := n.child(name)
	abs, materialize := n.root.resolveCreate(n.rel, name)
	if materialize {
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return nil, fs.ToErrno(err)
		}
	}
	if err := os.Symlink(target, abs); err != nil {
		return nil, fs.ToErrno(err)
	}
	var st syscall.Stat_t
	if err := syscall.Lstat(abs, &st); err != nil {
		return nil, fs.ToErrno(err)
	}
	out.Attr.FromStat(&st)
	child := &node{root: n.root, rel: rel}
	return n.NewInode(ctx, child, fs.StableAttr{Mode: typeBits(uint32(st.Mode))}), 0
}
