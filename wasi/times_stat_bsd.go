//go:build darwin || freebsd || netbsd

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
	return uint64(syscall.TimespecToNsec(st.Atimespec)), uint64(syscall.TimespecToNsec(st.Mtimespec)), uint64(syscall.TimespecToNsec(st.Ctimespec)), true
}
