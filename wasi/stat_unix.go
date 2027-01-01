//go:build !windows && !plan9

package wasi

import (
	"io/fs"
	"os"
	"syscall"
)

// getDevIno returns the device and inode of a file, from what is known of it:
// fi, the open file, or its name in root.
func getDevIno(fi fs.FileInfo, file *os.File, root *os.Root, name string) (dev, ino uint64) {
	if fi != nil {
		if st, ok := fi.Sys().(*syscall.Stat_t); ok {
			return uint64(st.Dev), uint64(st.Ino)
		}
	}
	if file != nil {
		if sfi, err := file.Stat(); err == nil {
			if st, ok := sfi.Sys().(*syscall.Stat_t); ok {
				return uint64(st.Dev), uint64(st.Ino)
			}
		}
	}
	if root != nil {
		if sfi, err := root.Stat(name); err == nil {
			if st, ok := sfi.Sys().(*syscall.Stat_t); ok {
				return uint64(st.Dev), uint64(st.Ino)
			}
		}
	}
	return 1, 1
}
