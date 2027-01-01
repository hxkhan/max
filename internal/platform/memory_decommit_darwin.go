//go:build darwin && !tinygo

package platform

import (
	"unsafe"

	"golang.org/x/sys/unix"
)

// On macOS MADV_DONTNEED only advises: the pages may keep their contents. Mapping new
// anonymous memory over the region is what makes it read as zero when committed again.
func decommitMemory(region []byte) error {
	if len(region) == 0 {
		return nil
	}
	_, err := unix.MmapPtr(-1, 0, unsafe.Pointer(&region[0]), uintptr(len(region)), unix.PROT_NONE, unix.MAP_ANON|unix.MAP_PRIVATE|unix.MAP_FIXED)
	return err
}
