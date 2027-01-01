package amd64

import (
	"testing"

	"github.com/hxkhan/max/internal/compiler/regalloc"
	"github.com/hxkhan/max/internal/ir"
)

func reg(v int64) ir.Arg    { return ir.Arg{Kind: ir.ArgReg, Value: v} }
func iconst(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: v} }

// memSumCode mirrors benchmark mem_sum: r6 = r2 << 2; r5 = r0 + r6; r5 = load r5.
func memSumCode() []ir.Inst {
	return []ir.Inst{
		{Kind: ir.InstI32Mov, Dst: reg(2), Args: []ir.Arg{iconst(0)}},
		{Kind: ir.InstI64Mov, Dst: reg(3), Args: []ir.Arg{iconst(0)}},
		ir.NewCondJump(ir.InstJumpAboveEq, ir.Arg{Kind: ir.ArgBranch, Value: 10}, reg(2), reg(1), false),
		{Kind: ir.InstI32Shl, Dst: reg(6), Args: []ir.Arg{reg(2), iconst(2)}},
		{Kind: ir.InstI32Add, Dst: reg(5), Args: []ir.Arg{reg(0), reg(6)}},
		{Kind: ir.InstI32Load, Dst: reg(5), Args: []ir.Arg{reg(5), iconst(0)}},
		{Kind: ir.InstI64ExtendI32U, Dst: reg(5), Args: []ir.Arg{reg(5)}},
		{Kind: ir.InstI64Add, Dst: reg(3), Args: []ir.Arg{reg(3), reg(5)}},
		{Kind: ir.InstI32Add, Dst: reg(2), Args: []ir.Arg{reg(2), iconst(1)}},
		{Kind: ir.InstJump, Args: []ir.Arg{iconst(2)}},
		{Kind: ir.InstI64Ret, Args: []ir.Arg{reg(3)}},
	}
}

func TestSIBFusable(t *testing.T) {
	if !regalloc.FindPairs(memSumCode(), nil, nil, fusable)[3] {
		t.Errorf("mem_sum shl+add should be fusable")
	}

	// The shifted value stays live on the branch that skips its redefinition:
	//   0: r2 = shl r0, 2
	//   1: r3 = add r0, r2
	//   2: jne.i32 4 r1, 0
	//   3: r2 = mov 0
	//   4: r4 = add r2, r3    <- reads the shl result when the branch is taken
	branchy := []ir.Inst{
		{Kind: ir.InstI32Shl, Dst: reg(2), Args: []ir.Arg{reg(0), iconst(2)}},
		{Kind: ir.InstI32Add, Dst: reg(3), Args: []ir.Arg{reg(0), reg(2)}},
		ir.NewCondJump(ir.InstJumpNotEqual, ir.Arg{Kind: ir.ArgBranch, Value: 4}, reg(1), iconst(0), false),
		{Kind: ir.InstI32Mov, Dst: reg(2), Args: []ir.Arg{iconst(0)}},
		{Kind: ir.InstI32Add, Dst: reg(4), Args: []ir.Arg{reg(2), reg(3)}},
		{Kind: ir.InstI32Ret, Args: []ir.Arg{reg(4)}},
	}
	branchy[4].Flags.SetJumpTarget(true)
	if regalloc.FindPairs(branchy, nil, nil, fusable)[0] {
		t.Errorf("shl result live across a branch must not be fused")
	}

	// add r2, r2: both operands are the temporary, so there is no separate base.
	double := []ir.Inst{
		{Kind: ir.InstI32Shl, Dst: reg(2), Args: []ir.Arg{reg(0), iconst(2)}},
		{Kind: ir.InstI32Add, Dst: reg(3), Args: []ir.Arg{reg(2), reg(2)}},
		{Kind: ir.InstI32Ret, Args: []ir.Arg{reg(3)}},
	}
	if regalloc.FindPairs(double, nil, nil, fusable)[0] {
		t.Errorf("add of the temporary to itself must not be fused")
	}
}

// A pair whose second instruction writes the register the first one's result was in reads
// that result nowhere else, although the register is live afterwards.
func TestFuseIntoSameRegister(t *testing.T) {
	code := []ir.Inst{
		{Kind: ir.InstI32Shl, Dst: reg(2), Args: []ir.Arg{reg(0), iconst(2)}},
		{Kind: ir.InstI32Add, Dst: reg(2), Args: []ir.Arg{reg(2), reg(1)}},
		{Kind: ir.InstI32Ret, Args: []ir.Arg{reg(2)}},
	}
	if !regalloc.FindPairs(code, nil, nil, fusable)[0] {
		t.Errorf("shl+add into the shl's own register should be fused")
	}
}

func TestFuseAndWithZeroTest(t *testing.T) {
	target := ir.Arg{Kind: ir.ArgBranch, Value: 3}
	code := func(and ir.InstKind, second ir.Inst, last ir.Arg) []ir.Inst {
		c := []ir.Inst{
			{Kind: and, Dst: reg(2), Args: []ir.Arg{reg(0), iconst(4)}},
			second,
			{Kind: ir.InstI32Ret, Args: []ir.Arg{reg(1)}},
			{Kind: ir.InstI32Ret, Args: []ir.Arg{last}},
		}
		c[3].Flags.SetJumpTarget(true)
		return c
	}
	for _, c := range []struct {
		name string
		code []ir.Inst
		want bool
	}{
		{"jump", code(ir.InstI32And, ir.NewCondJump(ir.InstJumpEqual, target, reg(2), iconst(0), false), reg(1)), true},
		{"set", code(ir.InstI64And, ir.NewSet(ir.InstSetNe, reg(1), reg(2), iconst(0), true), reg(1)), true},
		{"read at the target", code(ir.InstI32And, ir.NewCondJump(ir.InstJumpEqual, target, reg(2), iconst(0), false), reg(2)), false},
		{"other width", code(ir.InstI64And, ir.NewCondJump(ir.InstJumpEqual, target, reg(2), iconst(0), false), reg(1)), false},
		{"other constant", code(ir.InstI32And, ir.NewCondJump(ir.InstJumpEqual, target, reg(2), iconst(4), false), reg(1)), false},
		{"other condition", code(ir.InstI32And, ir.NewCondJump(ir.InstJumpLt, target, reg(2), iconst(0), false), reg(1)), false},
	} {
		if got := regalloc.FindPairs(c.code, nil, nil, fusable)[0]; got != c.want {
			t.Errorf("%s: fused = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestAnalyzeRegisters_SIBTempHasNoRegister(t *testing.T) {
	fn := &ir.Func{Code: memSumCode()}

	// Without fusion info, the shift temporary r6 is allocated a register.
	raNoFusion := analyzeRegisters(fn, nil, nil)
	if _, ok := webPhys(&raNoFusion, reg(6)); !ok {
		t.Fatalf("expected r6 to be promoted when fusion is not considered")
	}

	fused := regalloc.FindPairs(fn.Code, nil, nil, fusable)
	if !fused[3] {
		t.Fatalf("expected shl at index 3 to be fused")
	}
	ra := analyzeRegisters(fn, fused, nil)
	if p, ok := webPhys(&ra, reg(6)); ok {
		t.Errorf("fused shift temporary r6 must not consume a register, got %v", p)
	}
	for _, v := range []int64{0, 1, 2, 3, 5} {
		if _, ok := webPhys(&ra, reg(v)); !ok {
			t.Errorf("expected r%d to be promoted", v)
		}
	}
}
