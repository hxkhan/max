package regalloc

import (
	"slices"
	"testing"

	"github.com/hxkhan/max/internal/ir"
)

// A target that is not amd64: ten callee-saved registers and other numbers, as arm64 has.
var testTarget = Target{
	IntPool: []PoolReg{
		{Reg: 9, CallerSaved: true}, {Reg: 10, CallerSaved: true},
		{Reg: 19}, {Reg: 20}, {Reg: 21}, {Reg: 22}, {Reg: 23},
		{Reg: 24}, {Reg: 25}, {Reg: 26}, {Reg: 27}, {Reg: 28},
	},
	FloatPool:      []uint8{16, 17, 18},
	ParamRegs:      []uint8{0, 1, 2},
	ParamFloatRegs: []uint8{0, 1, 2},
	IsCallSite:     func(k ir.InstKind) bool { return k == ir.InstCallStatic },
}

func reg(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgReg, Value: v} }

// Analyze takes its registers from the target alone: more values live across a call
// than amd64 has callee-saved registers all get one here.
func TestAnalyzeUsesTheTarget(t *testing.T) {
	const n = 8
	var code []ir.Inst
	for v := int64(0); v < n; v++ {
		code = append(code, ir.Inst{Kind: ir.InstI64Mov, Dst: reg(v), Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: v}}})
	}
	code = append(code, ir.Inst{Kind: ir.InstCallStatic, Dst: reg(n)})
	for v := int64(0); v < n; v++ {
		for range 3 {
			code = append(code, ir.Inst{Kind: ir.InstI64Add, Dst: reg(n), Args: []ir.Arg{reg(n), reg(v)}})
		}
	}
	code = append(code, ir.Inst{Kind: ir.InstI64Ret, Args: []ir.Arg{reg(n)}})
	fn := &ir.Func{Code: code}

	ra := Analyze(fn, nil, nil, &testTarget)
	if !ra.HasCalls {
		t.Fatal("the call was not seen")
	}
	if ra.NumCalleeSavedUsed != n {
		t.Fatalf("%d callee-saved registers used, want %d", ra.NumCalleeSavedUsed, n)
	}
	var pool []uint8
	for _, r := range testTarget.IntPool {
		pool = append(pool, r.Reg)
	}
	seen := map[uint8]int64{}
	for _, p := range ra.Class[IntClass].Promoted {
		if !slices.Contains(pool, p.Phys) {
			t.Errorf("r%d is in register %d, which is not in the pool", p.Vreg, p.Phys)
		}
		if p.Vreg < n {
			if p.CallerSaved {
				t.Errorf("r%d crosses the call in caller-saved register %d", p.Vreg, p.Phys)
			}
			if other, dup := seen[p.Phys]; dup {
				t.Errorf("r%d and r%d share register %d while both live", other, p.Vreg, p.Phys)
			}
			seen[p.Phys] = p.Vreg
		}
	}
	if len(seen) != n {
		t.Errorf("%d of the %d values crossing the call got a register", len(seen), n)
	}
	if len(ra.Class[FloatClass].Promoted) != 0 {
		t.Errorf("float registers used by an integer function")
	}
}
