package mount

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"time"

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

// Mount mounts the union of repo+store at mountpoint and starts serving in the
// background. The returned server is live; call server.Unmount() to tear it
// down or server.Wait() to block until it is unmounted.
func Mount(repo, store, mountpoint string) (*fuse.Server, error) {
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
	server, err := fs.Mount(mountpoint, NewRoot(repo, store), opts)
	if err != nil {
		return nil, fmt.Errorf("mount %s: %w", mountpoint, err)
	}
	return server, nil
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
