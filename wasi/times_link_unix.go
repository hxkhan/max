//go:build linux || darwin || freebsd || openbsd

package wasi

import (
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

// linkSetTimes sets the times of the symbolic link name in root. The link's
// directory is opened through root, and the link is named relative to it,
// without being followed.
func linkSetTimes(root *os.Root, name string, atime, mtime time.Time) error {
	dir, err := root.Open(filepath.Dir(name))
	if err != nil {
		return err
	}
	defer dir.Close()

	spec := func(t time.Time) unix.Timespec {
		if t.IsZero() {
			return unix.Timespec{Nsec: utimeOmit}
		}
		return unix.NsecToTimespec(t.UnixNano())
	}
	ts := []unix.Timespec{spec(atime), spec(mtime)}

	conn, err := dir.SyscallConn()
	if err != nil {
		return err
	}
	var setErr error
	if err := conn.Control(func(fd uintptr) {
		setErr = unix.UtimesNanoAt(int(fd), filepath.Base(name), ts, unix.AT_SYMLINK_NOFOLLOW)
	}); err != nil {
		return err
	}
	if setErr != nil {
		return &os.PathError{Op: "utimensat", Path: name, Err: setErr}
	}
	return nil
}
