package wasi

import (
	"io/fs"
	"os"
	"syscall"
)

// getDevIno returns the file's device and its Qid path, which is unique on the device
// as an inode number is.
func getDevIno(fi fs.FileInfo, file *os.File, root *os.Root, name string) (dev, ino uint64) {
	if fi == nil && file != nil {
		fi, _ = file.Stat()
	}
	if fi == nil && root != nil {
		fi, _ = root.Stat(name)
	}
	if fi != nil {
		if d, ok := fi.Sys().(*syscall.Dir); ok {
			return uint64(d.Dev), d.Qid.Path
		}
	}
	return 1, 1
}
