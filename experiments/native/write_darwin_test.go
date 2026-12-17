//go:build nativeprobe && darwin && cgo

package native

import (
	"testing"

	"golang.org/x/sys/unix"
)

func watchWrite(t *testing.T, path string) func() {
	t.Helper()
	k, err := unix.Kqueue()
	must(t, err)
	t.Cleanup(func() { unix.Close(k) })
	fd, err := unix.Open(path, unix.O_EVTONLY, 0)
	must(t, err)
	t.Cleanup(func() { unix.Close(fd) })
	ev := unix.Kevent_t{Ident: uint64(fd), Filter: unix.EVFILT_VNODE, Flags: unix.EV_ADD | unix.EV_CLEAR, Fflags: unix.NOTE_WRITE}
	_, err = unix.Kevent(k, []unix.Kevent_t{ev}, nil, nil)
	must(t, err)
	return func() {
		events := make([]unix.Kevent_t, 1)
		n, err := unix.Kevent(k, nil, events, &unix.Timespec{Sec: 2})
		must(t, err)
		if n != 1 || events[0].Fflags&unix.NOTE_WRITE == 0 {
			t.Fatal("no NOTE_WRITE")
		}
	}
}
