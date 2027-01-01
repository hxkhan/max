//go:build windows && !tinygo

package platform

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

func allocCode(size int) ([]byte, error) {
	addr, err := windows.VirtualAlloc(0, uintptr(size), windows.MEM_COMMIT, windows.PAGE_READWRITE)
	if err != nil {
		return nil, fmt.Errorf("platform: VirtualAlloc error: %w", err)
	}
	var p unsafe.Pointer
	*(*uintptr)(unsafe.Pointer(&p)) = addr
	return unsafe.Slice((*byte)(p), size), nil
}

func makeExecutable(code []byte) error {
	var old uint32
	addr := uintptr(unsafe.Pointer(&code[0]))
	if err := windows.VirtualProtect(addr, uintptr(len(code)), windows.PAGE_EXECUTE_READ, &old); err != nil {
		return fmt.Errorf("platform: VirtualProtect error: %w", err)
	}
	return nil
}

func freeCode(code []byte) error {
	addr := uintptr(unsafe.Pointer(&code[0]))
	if err := windows.VirtualFree(addr, 0, windows.MEM_RELEASE); err != nil {
		return fmt.Errorf("platform: VirtualFree error: %w", err)
	}
	return nil
}
