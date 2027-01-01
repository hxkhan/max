//go:build !windows

package wasi

import (
	"io/fs"
	"os"
	"time"
)

func extractTimestamps(fi fs.FileInfo) (atim, mtim, ctim uint64) {
	if fi == nil {
		return 0, 0, 0
	}
	if a, m, c, ok := statTimes(fi); ok {
		return a, m, c
	}
	modNanos := uint64(fi.ModTime().UnixNano())
	return modNanos, modNanos, modNanos
}

// fileSetTimes reports false: times are set by name.
func fileSetTimes(file *os.File, atime, mtime time.Time) (done bool, err error) {
	return false, nil
}
