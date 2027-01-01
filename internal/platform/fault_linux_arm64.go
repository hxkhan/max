//go:build linux && !tinygo

package platform

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
)

// Offsets the handler reads, exported to fault_linux_arm64.s through go_asm.h.
const (
	envFaultPC = abi.OffsetFaultPC
	envGuardLo = abi.OffsetGuardLo
	envGuardHi = abi.OffsetGuardHi

	envStackGuardLo = abi.OffsetStackGuardLo
	envStackGuardHi = abi.OffsetStackGuardHi

	// ucontext_t is uc_flags, uc_link, uc_stack (24 bytes) and a 128-byte signal mask,
	// then uc_mcontext at 176: fault_address, regs[31], sp, pc.
	ucRegs = 176 + 8
	ucX19  = ucRegs + 19*8
	ucX20  = ucRegs + 20*8
	ucX30  = ucRegs + 30*8
	ucPC   = ucRegs + 32*8

	siAddr = 16 // siginfo_t.si_addr
)

// kernelSigaction is the arm64 kernel's struct sigaction, which has a restorer field
// like amd64's.
type kernelSigaction struct {
	handler  uintptr
	flags    uint64
	restorer uintptr
	mask     uint64
}

const (
	saSiginfo = 0x4
	saOnstack = 0x08000000
)

// The previous SIGSEGV and SIGBUS handlers (the Go runtime's), which Max's handler
// forwards every fault it does not claim to. Read by fault_linux_arm64.s.
var prevSegv, prevBus uintptr

// Implemented in fault_linux_arm64.s.
func sigHandler()
func sigHandlerPC() uintptr

// installFaultHandler puts Max's handler in front of the Go runtime's for SIGSEGV and
// SIGBUS, with the Go runtime's own flags and mask, as on amd64 (see
// fault_linux_amd64.go). The handler claims a fault in JIT code that hits a guard
// region of the Env in X19 by pointing the saved PC at the fault stub and returning;
// the kernel restores the rest of the context. Any other fault goes to the previous
// handler with the original arguments.
func installFaultHandler() error {
	for _, sig := range []struct {
		num  int
		prev *uintptr
	}{{int(syscall.SIGSEGV), &prevSegv}, {int(syscall.SIGBUS), &prevBus}} {
		var old kernelSigaction
		if _, _, e := syscall.RawSyscall6(syscall.SYS_RT_SIGACTION, uintptr(sig.num), 0, uintptr(unsafe.Pointer(&old)), 8, 0, 0); e != 0 {
			return fmt.Errorf("platform: rt_sigaction(%d): %w", sig.num, e)
		}
		if old.handler < 2 || old.flags&(saSiginfo|saOnstack) != saSiginfo|saOnstack {
			return fmt.Errorf("platform: unexpected handler for signal %d", sig.num)
		}
		*sig.prev = old.handler
		act := old
		act.handler = sigHandlerPC()
		if _, _, e := syscall.RawSyscall6(syscall.SYS_RT_SIGACTION, uintptr(sig.num), uintptr(unsafe.Pointer(&act)), 0, 8, 0, 0); e != 0 {
			return fmt.Errorf("platform: rt_sigaction(%d): %w", sig.num, e)
		}
	}
	return nil
}
