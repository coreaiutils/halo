//go:build nativeprobe && linux && cgo

package native

import (
	"encoding/binary"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func watchFile(t *testing.T, _ string, target string) func() bool {
	t.Helper()
	return observe(t, filepath.Dir(target), filepath.Base(target), unix.IN_MODIFY|unix.IN_CREATE|unix.IN_DELETE|unix.IN_MOVED_TO)
}

func watchWrite(t *testing.T, path string) func() {
	t.Helper()
	wait := observe(t, path, "", unix.IN_MODIFY|unix.IN_CREATE|unix.IN_MOVED_TO)
	return func() {
		t.Helper()
		if !wait() {
			t.Fatalf("no inotify write event for %s", path)
		}
	}
}

func observe(t *testing.T, path, name string, mask uint32) func() bool {
	t.Helper()
	fd, err := unix.InotifyInit1(unix.IN_CLOEXEC | unix.IN_NONBLOCK)
	must(t, err)
	t.Cleanup(func() { unix.Close(fd) })
	_, err = unix.InotifyAddWatch(fd, path, mask)
	must(t, err)
	return func() bool {
		deadline := time.Now().Add(2 * time.Second)
		poll := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		var buf [8192]byte
		for time.Now().Before(deadline) {
			n, err := unix.Poll(poll, max(0, int(time.Until(deadline).Milliseconds())))
			if err == unix.EINTR {
				continue
			}
			must(t, err)
			if n == 0 {
				return false
			}
			n, err = unix.Read(fd, buf[:])
			if err == unix.EINTR || err == unix.EAGAIN {
				continue
			}
			must(t, err)
			// Each record starts with a fixed header followed by a padded filename.
			for data := buf[:n]; len(data) > 0; {
				var event unix.InotifyEvent
				_, err := binary.Decode(data, binary.NativeEndian, &event)
				must(t, err)
				end := unix.SizeofInotifyEvent + int(event.Len)
				if event.Mask&mask != 0 && (name == "" || unix.ByteSliceToString(data[unix.SizeofInotifyEvent:end]) == name) {
					return true
				}
				data = data[end:]
			}
		}
		return false
	}
}
