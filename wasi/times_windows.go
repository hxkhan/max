//go:build windows

package wasi

import (
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

func extractTimestamps(fi fs.FileInfo) (atim, mtim, ctim uint64) {
	if fi == nil {
		return 0, 0, 0
	}
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		return uint64(d.LastAccessTime.Nanoseconds()),
			uint64(d.LastWriteTime.Nanoseconds()),
			uint64(d.CreationTime.Nanoseconds())
	}
	modNanos := uint64(fi.ModTime().UnixNano())
	return modNanos, modNanos, modNanos
}

// fileSetTimes sets the times of an open file through its handle.
func fileSetTimes(file *os.File, atime, mtime time.Time) (done bool, err error) {
	err = setHandleTimes(windows.Handle(file.Fd()), atime, mtime)
	runtime.KeepAlive(file)
	return true, err
}

func setHandleTimes(h windows.Handle, atime, mtime time.Time) error {
	var a, m *windows.Filetime
	if !atime.IsZero() {
		ft := windows.NsecToFiletime(atime.UnixNano())
		a = &ft
	}
	if !mtime.IsZero() {
		ft := windows.NsecToFiletime(mtime.UnixNano())
		m = &ft
	}
	return windows.SetFileTime(h, nil, a, m)
}

// linkSetTimes sets the times of the symbolic link name in root. The link's
// directory is opened through root, and the link is opened relative to that
// handle, as itself and not as what it leads to.
func linkSetTimes(root *os.Root, name string, atime, mtime time.Time) error {
	dir, err := root.Open(filepath.Dir(name))
	if err != nil {
		return err
	}
	defer dir.Close()

	base, err := windows.NewNTUnicodeString(filepath.Base(name))
	if err != nil {
		return err
	}
	oa := windows.OBJECT_ATTRIBUTES{
		RootDirectory: windows.Handle(dir.Fd()),
		ObjectName:    base,
	}
	oa.Length = uint32(unsafe.Sizeof(oa))

	var h windows.Handle
	var iosb windows.IO_STATUS_BLOCK
	err = windows.NtCreateFile(&h, windows.FILE_WRITE_ATTRIBUTES|windows.SYNCHRONIZE, &oa, &iosb, nil, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.FILE_OPEN,
		windows.FILE_OPEN_REPARSE_POINT|windows.FILE_SYNCHRONOUS_IO_NONALERT|windows.FILE_OPEN_FOR_BACKUP_INTENT,
		0, 0)
	runtime.KeepAlive(dir)
	if err != nil {
		if st, ok := err.(windows.NTStatus); ok {
			err = st.Errno()
		}
		return &os.PathError{Op: "open", Path: name, Err: err}
	}
	defer windows.CloseHandle(h)
	return setHandleTimes(h, atime, mtime)
}
