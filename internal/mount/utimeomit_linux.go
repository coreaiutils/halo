//go:build linux

package mount

import "golang.org/x/sys/unix"

// utimeOmit, as the Nsec of a Timespec passed to UtimesNanoAt, leaves that
// timestamp untouched. Linux exposes the constant directly.
const utimeOmit = unix.UTIME_OMIT
