package wasi

// errnoFromSyscall maps the system error err wraps to its WASI errno. Plan 9's system
// errors are strings, which errnoFromOS has already matched where it can.
func errnoFromSyscall(err error) (Errno, bool) { return 0, false }
