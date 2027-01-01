package amd64

import "github.com/hxkhan/max/internal/abi"

// features returns the instruction set extensions inst needs, from its opcode map and
// prefixes: everything else the assembler encodes is in the SSE2 baseline.
func features(inst *instruction) abi.CPUFeatures {
	if inst.flags&flag0F == 0 {
		return 0
	}
	op := inst.opcode
	switch {
	case inst.flags&flag38 != 0: // 0F 38
		switch {
		case op <= 0x0B || op >= 0x1C && op <= 0x1E:
			return abi.CPUSSSE3
		case op == 0x37 || op >= 0xF0 && op <= 0xF1: // pcmpgtq, crc32
			return abi.CPUSSE42
		}
		return abi.CPUSSE41
	case inst.flags&flag3A != 0: // 0F 3A
		switch {
		case op == 0x0F:
			return abi.CPUSSSE3
		case op >= 0x60 && op <= 0x63:
			return abi.CPUSSE42
		}
		return abi.CPUSSE41
	case inst.flags&flagF3 != 0: // F3 0F
		switch op {
		case 0xB8:
			return abi.CPUPOPCNT
		case 0xBC:
			return abi.CPUBMI1
		case 0xBD:
			return abi.CPULZCNT
		}
	}
	return 0
}
