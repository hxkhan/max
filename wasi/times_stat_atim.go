//go:build linux || openbsd || dragonfly || solaris || aix

package wasi

import (
	"io/fs"
	"syscall"
)

// statTimes returns the access, modification and status change times that the
// system recorded for the file, in nanoseconds.
func statTimes(fi fs.FileInfo) (atim, mtim, ctim uint64, ok bool) {
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, 0, false
	}
	return uint64(syscall.TimespecToNsec(st.Atim)), uint64(syscall.TimespecToNsec(st.Mtim)), uint64(syscall.TimespecToNsec(st.Ctim)), true
}
