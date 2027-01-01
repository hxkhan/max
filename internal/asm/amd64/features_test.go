package amd64

import (
	"testing"

	"github.com/hxkhan/max/internal/abi"
)

// The assembler records the extension each instruction needs, and none for the baseline.
func TestFeatures(t *testing.T) {
	for _, tc := range []struct {
		name string
		emit func(a *Assembler)
		want abi.CPUFeatures
	}{
		{"paddd", func(a *Assembler) { a.PadddRegReg(1, 2) }, 0},
		{"imul", func(a *Assembler) { a.ImulqRegReg(1, 2) }, 0},
		{"pshufb", func(a *Assembler) { a.PshufbRegReg(1, 2) }, abi.CPUSSSE3},
		{"pabsd", func(a *Assembler) { a.PabsdRegReg(1, 2) }, abi.CPUSSSE3},
		{"palignr", func(a *Assembler) { a.PalignrRegReg(1, 2, 3) }, abi.CPUSSSE3},
		{"pminsb", func(a *Assembler) { a.PminsbRegReg(1, 2) }, abi.CPUSSE41},
		{"pmulld", func(a *Assembler) { a.PmulldRegReg(1, 2) }, abi.CPUSSE41},
		{"ptest", func(a *Assembler) { a.PtestRegReg(1, 2) }, abi.CPUSSE41},
		{"pinsrq", func(a *Assembler) { a.PinsrqRegReg(1, 2, 1) }, abi.CPUSSE41},
		{"pextrb", func(a *Assembler) { a.PextrbRegReg(1, 2, 3) }, abi.CPUSSE41},
		{"roundss", func(a *Assembler) { a.RoundssRegReg(1, 2, 3) }, abi.CPUSSE41},
		{"pcmpgtq", func(a *Assembler) { a.PcmpgtqRegReg(1, 2) }, abi.CPUSSE42},
		{"popcnt", func(a *Assembler) { a.PopcntqRegReg(1, 2) }, abi.CPUPOPCNT},
		{"lzcnt", func(a *Assembler) { a.LzcntqRegReg(1, 2) }, abi.CPULZCNT},
		{"tzcnt", func(a *Assembler) { a.TzcntqRegReg(1, 2) }, abi.CPUBMI1},
	} {
		a := NewAssembler()
		tc.emit(a)
		if got := a.Features(); got != tc.want {
			t.Errorf("%s: features %v, want %v", tc.name, got, tc.want)
		}
	}

	a := NewAssembler()
	a.LzcntqRegReg(1, 2)
	a.PtestRegReg(1, 2)
	if got := a.Features(); got != abi.CPULZCNT|abi.CPUSSE41 {
		t.Errorf("features accumulate: got %v", got)
	}
	a.Reset()
	if got := a.Features(); got != 0 {
		t.Errorf("after Reset: %v", got)
	}
}
