//go:build linux && !tinygo

package platform

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/hxkhan/max/internal/abi"
)

// Offsets the handler reads, exported to fault_linux_amd64.s through go_asm.h.
const (
	envFaultPC = abi.OffsetFaultPC
	envGuardLo = abi.OffsetGuardLo
	envGuardHi = abi.OffsetGuardHi

	envStackGuardLo = abi.OffsetStackGuardLo
	envStackGuardHi = abi.OffsetStackGuardHi

	ucRdi = 40 + 8*8  // ucontext_t.uc_mcontext.gregs[REG_RDI]
	ucRip = 40 + 16*8 // ucontext_t.uc_mcontext.gregs[REG_RIP]

	siAddr = 16 // siginfo_t.si_addr
)

// kernelSigaction is the x86-64 kernel's struct sigaction.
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
// forwards every fault it does not claim to. Read by fault_linux_amd64.s.
var prevSegv, prevBus uintptr

// Implemented in fault_linux_amd64.s.
func sigHandler()
func sigHandlerPC() uintptr

// installFaultHandler puts Max's handler in front of the Go runtime's for SIGSEGV and
// SIGBUS, with the Go runtime's own flags, mask and restorer.
//
// The Go runtime requires SA_ONSTACK of any other handler, so the handler runs on the
// thread's signal stack, never on a goroutine stack. It claims a fault in JIT code that
// hits a guarded memory by pointing the saved RIP at the fault stub and returning; the
// kernel restores the rest of the context. Any other fault is forwarded by a tail jump
// to the previous handler with the original arguments, so the Go runtime handles it
// exactly as before. If the Go runtime later reinstalls its handler (for example after
// os/signal.Notify(syscall.SIGSEGV)), faults in guard regions crash the process; they
// are never misread as ordinary memory accesses.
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
