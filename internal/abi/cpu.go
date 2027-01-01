package abi

import "strings"

// CPUFeatures is a set of x86-64 instruction set extensions beyond the SSE2 baseline.
// Compiled code records the ones it uses, and the runtime refuses to run code that uses
// one the CPU lacks: such an instruction faults, or, for LZCNT, silently runs as BSR.
type CPUFeatures uint32

const (
	CPUSSSE3  CPUFeatures = 1 << iota // pshufb, palignr, pabs*, pmaddubsw, pmulhrsw
	CPUSSE41                          // pinsr*, pextr*, ptest, round*, pmulld, blendv*, pmin/max*
	CPUSSE42                          // pcmpgtq
	CPUPOPCNT                         // popcnt
	CPULZCNT                          // lzcnt (CPUID's ABM bit)
	CPUBMI1                           // tzcnt
)

var cpuFeatureNames = [...]string{"SSSE3", "SSE4.1", "SSE4.2", "POPCNT", "LZCNT", "BMI1"}

// String returns the features' names, separated by commas.
func (f CPUFeatures) String() string {
	var names []string
	for i, name := range cpuFeatureNames {
		if f&(1<<i) != 0 {
			names = append(names, name)
		}
	}
	if rest := f &^ (1<<len(cpuFeatureNames) - 1); rest != 0 {
		names = append(names, "unknown")
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ",")
}
