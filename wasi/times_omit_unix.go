//go:build linux || freebsd || openbsd

package wasi

import "golang.org/x/sys/unix"

// utimeOmit, as a timestamp's nanoseconds, leaves that time unchanged.
const utimeOmit = unix.UTIME_OMIT
