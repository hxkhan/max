//go:build !(windows || linux || openbsd || dragonfly || solaris || aix || darwin || freebsd || netbsd)

package wasi

import "io/fs"

// statTimes reports false: only the modification time is known.
func statTimes(fi fs.FileInfo) (atim, mtim, ctim uint64, ok bool) {
	return 0, 0, 0, false
}
