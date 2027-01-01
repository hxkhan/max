package wasi

import (
	"os"
	"time"
)

func validateAndComputeTimes(atim, mtim uint64, fstflags uint32) (*time.Time, *time.Time, Errno) {
	if fstflags&^0x0F != 0 {
		return nil, nil, ErrnoInval
	}
	if (fstflags&uint32(FstflagsAtim) != 0) && (fstflags&uint32(FstflagsAtimNow) != 0) {
		return nil, nil, ErrnoInval
	}
	if (fstflags&uint32(FstflagsMtim) != 0) && (fstflags&uint32(FstflagsMtimNow) != 0) {
		return nil, nil, ErrnoInval
	}

	var a, m *time.Time
	if fstflags&uint32(FstflagsAtimNow) != 0 {
		now := time.Now()
		a = &now
	} else if fstflags&uint32(FstflagsAtim) != 0 {
		t := time.Unix(0, int64(atim))
		a = &t
	}

	if fstflags&uint32(FstflagsMtimNow) != 0 {
		now := time.Now()
		m = &now
	} else if fstflags&uint32(FstflagsMtim) != 0 {
		t := time.Unix(0, int64(mtim))
		m = &t
	}

	return a, m, ErrnoSuccess
}

// setFileTimes sets the access and modification times of an open file, or of
// name in root; a nil time is left as it is. Without followSymlinks the times
// of a symbolic link are set, not those of the file it leads to.
//
// A file is reached through its handle where the system can set times on one,
// and otherwise by name through root, never by a path of the host's.
func setFileTimes(file *os.File, root *os.Root, name string, atime, mtime *time.Time, followSymlinks bool) error {
	if atime == nil && mtime == nil {
		return nil
	}
	// The zero time leaves a time unchanged, for os.Chtimes and here alike.
	var a, m time.Time
	if atime != nil {
		a = *atime
	}
	if mtime != nil {
		m = *mtime
	}

	if file != nil && followSymlinks {
		if done, err := fileSetTimes(file, a, m); done && (err == nil || root == nil) {
			return err
		}
	}
	if root == nil {
		return os.ErrInvalid
	}
	if !followSymlinks {
		fi, err := root.Lstat(name)
		if err != nil {
			return err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return linkSetTimes(root, name, a, m)
		}
	}
	return root.Chtimes(name, a, m)
}
