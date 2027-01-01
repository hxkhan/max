package platform

import "github.com/hxkhan/max/internal/abi"

func cpuid(leaf, subleaf uint32) (eax, ebx, ecx, edx uint32)

// hostCPU is the instruction set extensions this CPU has, of those compiled code uses.
var hostCPU = probeCPU()

func probeCPU() abi.CPUFeatures {
	var f abi.CPUFeatures
	maxLeaf, _, _, _ := cpuid(0, 0)
	_, _, ecx1, _ := cpuid(1, 0)
	for bit, feat := range map[uint]abi.CPUFeatures{9: abi.CPUSSSE3, 19: abi.CPUSSE41, 20: abi.CPUSSE42, 23: abi.CPUPOPCNT} {
		if ecx1&(1<<bit) != 0 {
			f |= feat
		}
	}
	if maxLeaf >= 7 {
		if _, ebx7, _, _ := cpuid(7, 0); ebx7&(1<<3) != 0 {
			f |= abi.CPUBMI1
		}
	}
	if maxExt, _, _, _ := cpuid(0x80000000, 0); maxExt >= 0x80000001 {
		if _, _, ecx, _ := cpuid(0x80000001, 0); ecx&(1<<5) != 0 {
			f |= abi.CPULZCNT
		}
	}
	return f
}

// CPUFeatures returns the instruction set extensions this CPU has, of those compiled
// code can use (see abi.CPUFeatures).
func CPUFeatures() abi.CPUFeatures { return hostCPU }
