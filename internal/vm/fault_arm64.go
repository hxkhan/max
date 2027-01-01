package vm

import (
	"github.com/hxkhan/max/internal/abi"
	"github.com/hxkhan/max/internal/platform"
)

// Offsets and codes used by fault_arm64.s, exported through go_asm.h.
const (
	envTmp                = abi.OffsetTmp
	envTrapCode           = abi.OffsetTrapCode
	envExitPC             = abi.OffsetExitPC
	trapMemoryOutOfBounds = uint64(abi.TrapCodeMemoryOutOfBounds)
	trapStackOverflow     = uint64(abi.TrapCodeStackOverflow)
)

// Implemented in fault_arm64.s.
func faultTrap()
func stackFaultTrap()
func faultTrapPCs() (memory, stack uintptr)

func init() {
	platform.SetFaultStub(faultTrapPCs())
}
