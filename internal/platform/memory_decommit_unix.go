//go:build (linux || freebsd || netbsd || openbsd || dragonfly || solaris) && !tinygo

package platform

import "golang.org/x/sys/unix"

// MADV_DONTNEED drops the pages of a private anonymous mapping, so they read as zero
// when committed again.
func decommitMemory(region []byte) error {
	if err := unix.Madvise(region, unix.MADV_DONTNEED); err != nil {
		return err
	}
	return unix.Mprotect(region, unix.PROT_NONE)
}
