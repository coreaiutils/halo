//go:build darwin

package mount

// utimeOmit, as the Nsec of a Timespec passed to UtimesNanoAt, leaves that
// timestamp untouched. golang.org/x/sys/unix does not export UTIME_OMIT on
// Darwin, so we use the value from <sys/stat.h> (#define UTIME_OMIT -2),
// honored by utimensat(2) since macOS 10.13. This is deliberately the real
// omit sentinel rather than 0, which would clobber the unset side to the epoch.
const utimeOmit = -2
