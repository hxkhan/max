//go:build darwin && !tinygo

package platform

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
)

// Offsets the handler reads, exported to fault_darwin_arm64.s through go_asm.h.
const (
	envFaultPC = abi.OffsetFaultPC
	envGuardLo = abi.OffsetGuardLo
	envGuardHi = abi.OffsetGuardHi

	envStackGuardLo = abi.OffsetStackGuardLo
	envStackGuardHi = abi.OffsetStackGuardHi

	ucMcontext = 48        // ucontext_t.uc_mcontext, a pointer
	mcX19      = 16 + 19*8 // __darwin_mcontext64.__ss.__x[19], after the 16 bytes of __es
	mcX20      = 16 + 20*8
	mcX30      = 16 + 30*8 // __ss.__lr
	mcPC       = 16 + 32*8 // __ss.__pc, after __fp, __lr and __sp

	siAddr = 24 // siginfo_t.si_addr
)

// sigactionT is struct sigaction of macOS, as its C library takes and returns it.
type sigactionT struct {
	handler uintptr
	mask    uint32
	flags   int32
}

const (
	saOnstack = 0x1
	saSiginfo = 0x40
)

// The previous SIGSEGV and SIGBUS handlers (the Go runtime's), which Max's handler
// forwards every fault it does not claim to. Read by fault_darwin_arm64.s.
var prevSegv, prevBus uintptr

// Implemented in fault_darwin_arm64.s.
func sigHandler()
func sigHandlerPC() uintptr

// The C library's sigaction: Go programs on macOS make no system calls of their own.
//
//go:cgo_import_dynamic libc_sigaction sigaction "/usr/lib/libSystem.B.dylib"

var libc_sigaction_trampoline_addr uintptr

//go:linkname syscall_rawSyscall syscall.rawSyscall
func syscall_rawSyscall(fn, a1, a2, a3 uintptr) (r1, r2 uintptr, err syscall.Errno)

func sigaction(sig int, act, old *sigactionT) error {
	if _, _, e := syscall_rawSyscall(libc_sigaction_trampoline_addr, uintptr(sig), uintptr(unsafe.Pointer(act)), uintptr(unsafe.Pointer(old))); e != 0 {
		return fmt.Errorf("platform: sigaction(%d): %w", sig, e)
	}
	return nil
}

// installFaultHandler puts Max's handler in front of the Go runtime's for SIGSEGV and
// SIGBUS (an access to a page without permissions is a SIGBUS on macOS), with the Go
// runtime's own flags and mask, as on Linux: see fault_linux_arm64.go. The differences
// are the layout of what the kernel passes, and that the C library's sigaction puts its
// own trampoline between the kernel and the handler, which the handler returns to.
func installFaultHandler() error {
	for _, sig := range []struct {
		num  int
		prev *uintptr
	}{{int(syscall.SIGSEGV), &prevSegv}, {int(syscall.SIGBUS), &prevBus}} {
		var old sigactionT
		if err := sigaction(sig.num, nil, &old); err != nil {
			return err
		}
		if old.handler < 2 || old.flags&(saSiginfo|saOnstack) != saSiginfo|saOnstack {
			return fmt.Errorf("platform: unexpected handler for signal %d", sig.num)
		}
		*sig.prev = old.handler
		act := old
		act.handler = sigHandlerPC()
		if err := sigaction(sig.num, &act, nil); err != nil {
			return err
		}
	}
	return nil
}
