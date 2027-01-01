//go:build windows && !tinygo

package platform

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

func reserveMemory(size int) ([]byte, error) {
	addr, err := windows.VirtualAlloc(0, uintptr(size), windows.MEM_RESERVE, windows.PAGE_NOACCESS)
	if err != nil {
		return nil, fmt.Errorf("platform: VirtualAlloc reserve: %w", err)
	}
	var p unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&p)) = addr
	return unsafe.Slice((*byte)(p), size), nil
}

func commitMemory(region []byte) error {
	addr := uintptr(unsafe.Pointer(&region[0]))
	if _, err := windows.VirtualAlloc(addr, uintptr(len(region)), windows.MEM_COMMIT, windows.PAGE_READWRITE); err != nil {
		return fmt.Errorf("platform: VirtualAlloc commit: %w", err)
	}
	return nil
}

func decommitMemory(region []byte) error {
	addr := uintptr(unsafe.Pointer(&region[0]))
	if err := windows.VirtualFree(addr, uintptr(len(region)), windows.MEM_DECOMMIT); err != nil {
		return fmt.Errorf("platform: VirtualFree decommit: %w", err)
	}
	return nil
}

func releaseMemory(reservation []byte) error {
	addr := uintptr(unsafe.Pointer(&reservation[0]))
	if err := windows.VirtualFree(addr, 0, windows.MEM_RELEASE); err != nil {
		return fmt.Errorf("platform: VirtualFree release: %w", err)
	}
	return nil
}
