//go:build solaris && !tinygo

package platform

import "golang.org/x/sys/unix"

func allocCode(size int) ([]byte, error) {
	return unix.Mmap(
		-1,
		0,
		size,
		unix.PROT_READ|unix.PROT_WRITE,
		unix.MAP_ANON|unix.MAP_PRIVATE,
	)
}

func makeExecutable(code []byte) error {
	return unix.ENOTSUP
}

func freeCode(code []byte) error {
	return unix.Munmap(code)
}
