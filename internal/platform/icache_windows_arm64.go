package platform

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var procFlushInstructionCache = windows.NewLazySystemDLL("kernel32.dll").NewProc("FlushInstructionCache")

// codeWritten tells the processor that code holds new instructions. On arm64 the
// instruction cache does not follow writes to memory by itself, and Windows flushes it
// through FlushInstructionCache: a program is not meant to use the cache instructions
// itself there.
func codeWritten(code []byte) {
	if len(code) == 0 {
		return
	}
	procFlushInstructionCache.Call(uintptr(windows.CurrentProcess()), uintptr(unsafe.Pointer(&code[0])), uintptr(len(code)))
}
