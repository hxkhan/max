//go:build !plan9

package wasi

import (
	"errors"
	"syscall"
)

// errnoFromSyscall maps the system error err wraps, if any, to its WASI errno.
func errnoFromSyscall(err error) (Errno, bool) {
	var sysErr syscall.Errno
	if !errors.As(err, &sysErr) {
		return 0, false
	}
	switch sysErr {
	case syscall.EACCES:
		return ErrnoAcces, true
	case syscall.EEXIST, syscall.Errno(80), syscall.Errno(183): // 80 = ERROR_FILE_EXISTS, 183 = ERROR_ALREADY_EXISTS
		return ErrnoExist, true
	case syscall.ENOENT:
		return ErrnoNoent, true
	case syscall.ENOTDIR:
		return ErrnoNotdir, true
	case syscall.EISDIR:
		return ErrnoIsdir, true
	case syscall.ENOTEMPTY:
		return ErrnoNotempty, true
	case syscall.EBADF:
		return ErrnoBadf, true
	case syscall.EINVAL, syscall.Errno(131): // 131 = ERROR_NEGATIVE_SEEK on Windows
		return ErrnoInval, true
	case syscall.EMFILE:
		return ErrnoMfile, true
	case syscall.ENFILE:
		return ErrnoNfile, true
	case syscall.ENOSPC:
		return ErrnoNospc, true
	case syscall.EPIPE:
		return ErrnoPipe, true
	case syscall.EROFS:
		return ErrnoRofs, true
	case syscall.EPERM:
		return ErrnoPerm, true
	case syscall.ENOSYS:
		return ErrnoNosys, true
	case syscall.EINTR:
		return ErrnoIntr, true
	case syscall.EAGAIN:
		return ErrnoAgain, true
	case syscall.EBUSY:
		return ErrnoBusy, true
	case syscall.EFBIG:
		return ErrnoFbig, true
	case syscall.ENAMETOOLONG:
		return ErrnoNametoolong, true
	default:
		return ErrnoIo, true
	}
}
