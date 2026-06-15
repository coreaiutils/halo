// Package mount provides the union FUSE filesystem that presents a repository
// merged with its AI-context store, plus the mount/umount lifecycle.
//
// The union has two backing branches:
//
//	repo  — the real repository (read/write passthrough)
//	store — the AI-context store holding CLAUDE.md and .claude/
//
// Resolution of an EXISTING path prefers the store, so the AI files (which live
// only in the store) win. Creation of a NEW entry is path-preserving: it lands
// in whichever branch already owns the parent directory, preferring the repo at
// shared directories (e.g. the root). The net effect, with no copy-back daemon:
//
//	edit src/main.go            -> repo   (parent src/ exists only in repo)
//	edit CLAUDE.md              -> store  (lives only in store)
//	new  .claude/commands/x.md  -> store  (parent .claude/ exists only in store)
//	new  top-level file         -> repo   (root resolves repo-first)
package mount

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"syscall"

	"github.com/alexrios/halo/internal/store"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
	"golang.org/x/sys/unix"
)

// uroot holds the two backing branch roots shared by every node in the mount.
type uroot struct {
	repo  string
	store string
}

// resolve returns the backing absolute path for an existing rel path, store
// first so AI files win, then repo.
func (r *uroot) resolve(rel string) (abs string, ok bool) {
	s := filepath.Join(r.store, rel)
	if _, err := os.Lstat(s); err == nil {
		return s, true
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
// At the root a managed name (CLAUDE.md, .claude) must always land in the store,
// so a recreated managed file never escapes back into the repo; other root
// entries prefer the repo.
//
// Below the root we route to whichever branch owns the VISIBLE parent, i.e. the
// one resolve() shows. This matters when both branches hold the parent dir (e.g.
// a store .claude shadowing a repo .claude): resolve() surfaces the store dir,
// so its new children must land in the store too. Routing by mere repo presence
// (as createBranch does) would write them into the hidden repo dir, leaking
// managed content into the repo. resolve() reports the store branch first, so
// withinBranch(abs, store) tells us which branch is actually visible.
//
// If the parent doesn't resolve at all (can't happen via FUSE, since Lookup
// gates child ops on an existing parent) we keep prior behavior via createBranch.
func (r *uroot) branchFor(parentRel, name string) string {
	if parentRel == "" {
		if slices.Contains(store.Managed, name) {
			return r.store
		}
		return r.createBranch(parentRel) // shared root prefers repo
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

// node is one inode in the union, identified by its path relative to the mount
// root ("" is the root).
type node struct {
	fs.Inode
	root *uroot
	rel  string
}

// NewRoot builds the union root node for the given repo and store directories.
func NewRoot(repo, store string) fs.InodeEmbedder {
	return &node{root: &uroot{repo: repo, store: store}}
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

func (n *node) Lookup(ctx context.Context, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	rel := n.child(name)
	abs, ok := n.root.resolve(rel)
	if !ok {
		return nil, syscall.ENOENT
	}
	var st syscall.Stat_t
	if err := syscall.Lstat(abs, &st); err != nil {
		return nil, fs.ToErrno(err)
	}
	out.Attr.FromStat(&st)
	child := &node{root: n.root, rel: rel}
	return n.NewInode(ctx, child, fs.StableAttr{Mode: typeBits(uint32(st.Mode))}), 0
}

func (n *node) Readdir(ctx context.Context) (fs.DirStream, syscall.Errno) {
	seen := map[string]bool{}
	var entries []fuse.DirEntry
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
	return fs.NewListDirStream(entries), 0
}

func direntType(de os.DirEntry) uint32 {
	switch t := de.Type(); {
	case t.IsDir():
		return syscall.S_IFDIR
	case t&os.ModeSymlink != 0:
		return syscall.S_IFLNK
	default:
		return syscall.S_IFREG
	}
}

func (n *node) Getattr(ctx context.Context, f fs.FileHandle, out *fuse.AttrOut) syscall.Errno {
	abs, ok := n.root.resolve(n.rel)
	if !ok {
		return syscall.ENOENT
	}
	var st syscall.Stat_t
	if err := syscall.Lstat(abs, &st); err != nil {
		return fs.ToErrno(err)
	}
	out.FromStat(&st)
	return 0
}

func (n *node) Setattr(ctx context.Context, f fs.FileHandle, in *fuse.SetAttrIn, out *fuse.AttrOut) syscall.Errno {
	abs, ok := n.root.resolve(n.rel)
	if !ok {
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
	rel := n.child(name)
	branch := n.root.branchFor(n.rel, name)
	abs := filepath.Join(branch, rel)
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
	rel := n.child(name)
	abs := filepath.Join(n.root.branchFor(n.rel, name), rel)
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

// Unlink deletes the visible entry without an overlay whiteout. With a managed
// name shadowed in both branches, removing the store copy would reveal the repo
// copy underneath. halo accepts this: managed names are assumed to live only in
// the store (enforced at `halo init` by store.MoveIn's refusal to clobber an
// existing repo copy), so in normal use no shadowed repo copy exists to reveal.
// Whiteouts are therefore intentionally not implemented.
func (n *node) Unlink(ctx context.Context, name string) syscall.Errno {
	abs, ok := n.root.resolve(n.child(name))
	if !ok {
		return syscall.ENOENT
	}
	return fs.ToErrno(syscall.Unlink(abs))
}

func (n *node) Rmdir(ctx context.Context, name string) syscall.Errno {
	abs, ok := n.root.resolve(n.child(name))
	if !ok {
		return syscall.ENOENT
	}
	return fs.ToErrno(syscall.Rmdir(abs))
}

func (n *node) Rename(ctx context.Context, name string, newParent fs.InodeEmbedder, newName string, flags uint32) syscall.Errno {
	// We don't support RENAME_EXCHANGE/RENAME_NOREPLACE: their atomic semantics
	// can't be honored across the two branches, so reject any nonzero flags.
	if flags != 0 {
		return syscall.EINVAL
	}
	src, ok := n.root.resolve(n.child(name))
	if !ok {
		return syscall.ENOENT
	}
	np, ok := newParent.(*node)
	if !ok {
		return syscall.EXDEV
	}
	dstBranch, errno := n.root.renameDstBranch(src, np.rel, newName)
	if errno != 0 {
		return errno
	}
	dst := filepath.Join(dstBranch, np.child(newName))
	return fs.ToErrno(syscall.Rename(src, dst))
}

// renameDstBranch picks the branch the rename destination must land in, given
// the source's backing path and the destination's parent dir and name.
//
// If a visible destination already exists, the rename must target the branch
// that owns it (so we never write a hidden shadow over the store's managed
// file); a cross-branch overwrite is refused with EXDEV. If the destination is
// new, route it with branchFor. Either way the result must stay within the
// source's branch, preserving the no-cross-branch-relocation invariant.
func (r *uroot) renameDstBranch(src, dstParentRel, newName string) (string, syscall.Errno) {
	var dstBranch string
	if vis, ok := r.resolve(filepath.Join(dstParentRel, newName)); ok {
		// Overwrite: the destination branch is whichever branch owns the visible
		// file. resolve() returns a path under exactly one of the two roots.
		switch {
		case withinBranch(vis, r.store):
			dstBranch = r.store
		default:
			dstBranch = r.repo
		}
	} else {
		dstBranch = r.branchFor(dstParentRel, newName)
	}
	// Cross-branch renames would silently relocate content between the repo and
	// the store; refuse them rather than corrupt the separation.
	if !withinBranch(src, dstBranch) {
		return "", syscall.EXDEV
	}
	return dstBranch, 0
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
	return []byte(target), 0
}

func (n *node) Symlink(ctx context.Context, target, name string, out *fuse.EntryOut) (*fs.Inode, syscall.Errno) {
	rel := n.child(name)
	abs := filepath.Join(n.root.branchFor(n.rel, name), rel)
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
