//go:build !(windows || linux || darwin || freebsd || openbsd)

package wasi

import (
	"errors"
	"os"
	"time"
)

// linkSetTimes is not supported: there is no way here to set a link's times
// without naming it by a path that could lead elsewhere.
func linkSetTimes(root *os.Root, name string, atime, mtime time.Time) error {
	return &os.PathError{Op: "utimensat", Path: name, Err: errors.ErrUnsupported}
}
