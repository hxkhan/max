//go:build (linux || darwin || freebsd || netbsd || openbsd || dragonfly || solaris) && !tinygo

package platform

import "golang.org/x/sys/unix"

// A PROT_NONE private mapping is not charged against the commit limit; pages are
// charged once mprotect makes them writable.
func reserveMemory(size int) ([]byte, error) {
	return unix.Mmap(-1, 0, size, unix.PROT_NONE, unix.MAP_ANON|unix.MAP_PRIVATE)
}

func commitMemory(region []byte) error {
	return unix.Mprotect(region, unix.PROT_READ|unix.PROT_WRITE)
}

func releaseMemory(reservation []byte) error {
	return unix.Munmap(reservation)
}
