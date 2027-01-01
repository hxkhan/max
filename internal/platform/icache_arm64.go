//go:build !darwin && !windows

package platform

import "unsafe"

func flushICache(start, end uintptr)

// codeWritten tells the processor that code holds new instructions. On arm64 the
// instruction cache does not follow writes to memory by itself.
func codeWritten(code []byte) {
	if len(code) == 0 {
		return
	}
	start := uintptr(unsafe.Pointer(&code[0]))
	flushICache(start, start+uintptr(len(code)))
}
