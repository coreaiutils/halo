package mount

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"

	"github.com/alexrios/halo/internal/registry"
	"github.com/hanwen/go-fuse/v2/fs"
	"github.com/hanwen/go-fuse/v2/fuse"
)

// EngineAvailable reports whether a usable FUSE engine is present, with an
// actionable error if not.
func EngineAvailable() error {
	switch runtime.GOOS {
	case "linux":
		if _, err := exec.LookPath("fusermount3"); err == nil {
			return nil
		}
		if _, err := exec.LookPath("fusermount"); err == nil {
			return nil
		}
		return fmt.Errorf("FUSE not found: install it (e.g. `sudo apt install fuse3`)")
	case "darwin":
		if _, err := os.Stat("/Library/Filesystems/macfuse.fs"); err == nil {
			return nil
		}
		if _, err := os.Stat("/Library/Filesystems/osxfuse.fs"); err == nil {
			return nil
		}
		return fmt.Errorf("macFUSE not found: install it (`brew install --cask macfuse`)")
	default:
		return fmt.Errorf("unsupported platform %q; use --lite", runtime.GOOS)
	}
}

// mountTimeout bounds how long we wait for the FUSE mount to come up. A present-
// but-unusable engine (e.g. the macFUSE kext not loaded/approved on macOS) can
// make fs.Mount block indefinitely instead of failing; the timeout turns that
// wedge into an error so callers can fall back to lite or abort cleanly. Well
// under MountCmd's 30s readiness backstop so this fires first with a clear cause.
const mountTimeout = 10 * time.Second

// Mount mounts the union of repo+store at mountpoint and starts serving in the
// background. The returned server is live; call server.Unmount() to tear it
// down or server.Wait() to block until it is unmounted.
func Mount(entry registry.Entry, managed []string, projections []Projection) (*fuse.Server, error) {
	root, err := newUnion(entry, managed, projections)
	if err != nil {
		return nil, err
	}
	repo, mountpoint := entry.RealPath, entry.Mount
	if err := os.MkdirAll(mountpoint, 0o755); err != nil {
		return nil, err
	}
	opts := &fs.Options{
		// Underlying files change out-of-band (the agent edits the real repo),
		// so keep caches short to avoid serving stale metadata.
		EntryTimeout: new(time.Second),
		AttrTimeout:  new(time.Second),
	}
	opts.MountOptions.FsName = "halo:" + repo
	opts.MountOptions.Name = "halo"

	type result struct {
		server *fuse.Server
		err    error
	}
	// Buffered so the goroutine can always send and exit even after we time out.
	done := make(chan result, 1)
	go func() {
		server, err := fs.Mount(mountpoint, root, opts)
		done <- result{server, err}
	}()

	select {
	case r := <-done:
		if r.err != nil {
			return nil, fmt.Errorf("mount %s: %w", mountpoint, r.err)
		}
		return r.server, nil
	case <-time.After(mountTimeout):
		// fs.Mount is wedged. Reap a late-arriving server so a mount that comes
		// up after we've given up doesn't leak a live mount behind our back.
		go func() {
			if r := <-done; r.server != nil {
				_ = r.server.Unmount()
			}
		}()
		return nil, fmt.Errorf("mount %s: timed out after %s; is the FUSE engine usable? (on macOS the macFUSE kext may need approval)", mountpoint, mountTimeout)
	}
}

// Mounted reports whether a path is currently a mountpoint by checking whether
// it is a mount boundary (its device differs from its parent's).
func Mounted(mountpoint string) bool {
	var st, parent syscall.Stat_t
	if err := syscall.Stat(mountpoint, &st); err != nil {
		return false
	}
	if err := syscall.Stat(mountpoint+"/..", &parent); err != nil {
		return false
	}
	return st.Dev != parent.Dev
}

// Umount tears down a mountpoint left running by a detached server.
func Umount(mountpoint string) error {
	switch runtime.GOOS {
	case "linux":
		bin := "fusermount3"
		if _, err := exec.LookPath(bin); err != nil {
			bin = "fusermount"
		}
		out, err := exec.Command(bin, "-u", mountpoint).CombinedOutput()
		if err != nil {
			return fmt.Errorf("%s -u: %v: %s", bin, err, out)
		}
		return nil
	default:
		out, err := exec.Command("umount", mountpoint).CombinedOutput()
		if err != nil {
			return fmt.Errorf("umount: %v: %s", err, out)
		}
		return nil
	}
}
