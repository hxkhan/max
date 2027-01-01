//go:build !tinygo

package platform

import (
	"fmt"

	"golang.org/x/sys/windows"

	"github.com/hxkhan/max/internal/abi"
)

// Offsets the handlers read, exported to fault_windows_arm64.s through go_asm.h.
const (
	envFaultPC = abi.OffsetFaultPC
	envGuardLo = abi.OffsetGuardLo
	envGuardHi = abi.OffsetGuardHi

	envStackGuardLo = abi.OffsetStackGuardLo
	envStackGuardHi = abi.OffsetStackGuardHi

	ctxX8  = 0x08 + 8*8 // CONTEXT (winnt.h, arm64): X0-X28, Fp and Lr start at 8
	ctxX9  = 0x08 + 9*8
	ctxX19 = 0x08 + 19*8
	ctxX20 = 0x08 + 20*8
	ctxX30 = 0x08 + 30*8
	ctxSp  = 0x100
	ctxPc  = 0x108

	recFaultAddr = 40 // EXCEPTION_RECORD.ExceptionInformation[1]

	tebStackBase  = 0x08 // NT_TIB, at the start of the TEB that X18 holds
	tebStackLimit = 0x10
)

// Implemented in fault_windows_arm64.s.
func vehHandler()
func vchHandler()
func faultResume()
func handlerPCs() (veh, vch, resume uintptr)

// installFaultHandler adds Max's vectored exception and continue handlers at the front
// of their lists, ahead of the Go runtime's, as on amd64 (see fault_windows_amd64.go
// for why there are two, and why a claimed fault resumes through faultResume). The real
// stack pointer travels in X8 and the fault stub in X9, which are scratch registers of
// compiled code and dead at a trap.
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
