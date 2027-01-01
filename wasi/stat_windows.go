//go:build windows

package wasi

import (
	"io/fs"
	"os"
	"syscall"
)

func getDevInoFromFile(file *os.File) (dev, ino uint64) {
	if file == nil {
		return 0, 0
	}
	var fi syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &fi); err == nil {
		dev = uint64(fi.VolumeSerialNumber)
		ino = (uint64(fi.FileIndexHigh) << 32) | uint64(fi.FileIndexLow)
	}
	return
}

// getDevIno returns the volume and file index of a file: of the open file,
// or else of the one that name leads to in root.
func getDevIno(fi fs.FileInfo, file *os.File, root *os.Root, name string) (dev, ino uint64) {
	if file != nil {
		dev, ino = getDevInoFromFile(file)
		if dev != 0 || ino != 0 {
			return
		}
	}
	if root != nil {
		if f, err := root.Open(name); err == nil {
			dev, ino = getDevInoFromFile(f)
			_ = f.Close()
			if dev != 0 || ino != 0 {
				return
			}
		}
	}
	return 1, 1
}
