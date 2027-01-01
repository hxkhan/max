//go:build !tinygo

package platform

import "unsafe"

// The C library's sys_icache_invalidate, which is how macOS wants the instruction
// cache told of new code. Its trampoline is in fault_darwin_arm64.s.
//
//go:cgo_import_dynamic libc_sys_icache_invalidate sys_icache_invalidate "/usr/lib/libSystem.B.dylib"

var libc_sys_icache_invalidate_trampoline_addr uintptr

// codeWritten tells the processor that code holds new instructions. On arm64 the
// instruction cache does not follow writes to memory by itself.
func codeWritten(code []byte) {
	if len(code) == 0 {
		return
	}
	// The function returns nothing, so what rawSyscall reads as its result means nothing.
	syscall_rawSyscall(libc_sys_icache_invalidate_trampoline_addr, uintptr(unsafe.Pointer(&code[0])), uintptr(len(code)), 0)
}
