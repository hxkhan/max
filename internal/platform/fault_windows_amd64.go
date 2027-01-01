//go:build windows && !tinygo

package platform

import (
	"fmt"

	"golang.org/x/sys/windows"

	"github.com/hxkhan/max/internal/abi"
)

// Offsets the handlers read, exported to fault_windows_amd64.s through go_asm.h.
const (
	envFaultPC = abi.OffsetFaultPC
	envGuardLo = abi.OffsetGuardLo
	envGuardHi = abi.OffsetGuardHi

	envStackGuardLo = abi.OffsetStackGuardLo
	envStackGuardHi = abi.OffsetStackGuardHi

	ctxRsp = 0x98 // CONTEXT (winnt.h, amd64)
	ctxRdi = 0xB0
	ctxR8  = 0xB8
	ctxR9  = 0xC0
	ctxRip = 0xF8

	recFaultAddr = 40 // EXCEPTION_RECORD.ExceptionInformation[1]
)

// Implemented in fault_windows_amd64.s.
func vehHandler()
func vchHandler()
func faultResume()
func handlerPCs() (veh, vch, resume uintptr)

// installFaultHandler adds Max's vectored exception and continue handlers at the front
// of their lists, ahead of the Go runtime's, which are installed at startup.
//
// The exception handler claims access violations in JIT code that hit a guarded
// memory; for any other exception it returns EXCEPTION_CONTINUE_SEARCH, so Go and the
// rest of the system see it as before. The continue handler exists because Windows runs
// the continue handlers even after an exception handler resumed execution, and the Go
// runtime's last one aborts the process for any exception; Max's resumes again, before
// Go's, when the context is the one its exception handler prepared. (Wasmtime found and
// solved the same problem through wasmtime-go.)
//
// A resumed context's stack pointer must lie within the thread's system stack, which a
// goroutine stack is not. So, as the Go runtime does for its own panics, the handler
// resumes at faultResume with RSP inside the thread's stack, the real RSP in R8 and the
// fault stub in R9; faultResume restores RSP and jumps. R8 and R9 are dead at a trap,
// which leaves through the exit path that restores the Go registers.
func installFaultHandler() error {
	veh, vch, _ := handlerPCs()
	kernel32 := windows.NewLazySystemDLL("kernel32.dll")
	add := kernel32.NewProc("AddVectoredExceptionHandler")
	if h, _, err := add.Call(1, veh); h == 0 {
		return fmt.Errorf("platform: AddVectoredExceptionHandler: %w", err)
	}
	addContinue := kernel32.NewProc("AddVectoredContinueHandler")
	if h, _, err := addContinue.Call(1, vch); h == 0 {
		return fmt.Errorf("platform: AddVectoredContinueHandler: %w", err)
	}
	return nil
}
