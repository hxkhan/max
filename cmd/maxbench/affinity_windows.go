package main

import (
	"fmt"
	"syscall"
)

// setAffinity restricts this process, and so every benchmark process it starts, to the
// logical CPUs in mask. On hybrid CPUs, pinning to the performance cores keeps the
// scheduler from moving benchmarks onto slower efficiency cores mid-run.
func setAffinity(mask uint64) error {
	kernel32 := syscall.NewLazyDLL("kernel32.dll")
	proc, _ := syscall.GetCurrentProcess()
	r, _, err := kernel32.NewProc("SetProcessAffinityMask").Call(uintptr(proc), uintptr(mask))
	if r == 0 {
		return fmt.Errorf("SetProcessAffinityMask(%#x): %v", mask, err)
	}
	return nil
}
