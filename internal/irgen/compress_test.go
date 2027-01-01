package irgen

import (
	"testing"

	"github.com/hxkhan/max/internal/ir"
)

func TestCompressFuncSlots_StraightLine(t *testing.T) {
	// Function with 1 param (r0), and two sequential temporaries (r1, r2)
	// r1 is defined at 0 and used at 1.
	// r2 is defined at 2 and used at 3.
	// Both r1 and r2 should share slot 1!
	fn := &ir.Func{
		NumLocals: 1,
		Out: &ir.CompiledFunc{
			FrameSlots: 3,
		},
		Code: []ir.Inst{
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 1}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 0}, {Kind: ir.ArgIntConst, Value: 10}}},
			{Kind: ir.InstI64Mul, Dst: ir.Arg{Kind: ir.ArgReg, Value: 1}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 1}, {Kind: ir.ArgIntConst, Value: 2}}},
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 0}, {Kind: ir.ArgIntConst, Value: 20}}},
			{Kind: ir.InstI64Ret, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 2}}},
		},
	}

	compressFuncSlots(fn)

	// Since r1 and r2 do not overlap, max allocated slot should be 1, so FrameSlots == 2 (slot 0 for param, slot 1 for tmp)
	if fn.Out.FrameSlots != 2 {
		t.Errorf("expected FrameSlots to be compressed to 2, got %d", fn.Out.FrameSlots)
	}

	// r2 should have been rewritten to r1 (slot 1)
	if fn.Code[2].Dst.Value != 1 {
		t.Errorf("expected r2 to be rewritten to slot 1, got %d", fn.Code[2].Dst.Value)
	}
	if fn.Code[3].Args[0].Value != 1 {
		t.Errorf("expected ret arg to be rewritten to slot 1, got %d", fn.Code[3].Args[0].Value)
	}
}

func TestCompressFuncSlots_LoopCarriedSafety(t *testing.T) {
	// Function with 1 param (r0):
	//   0: r1 = 0 (accumulator)
	//   1: r2 = 10 (loop counter)
	// .L2: (inst 2)
	//   2: r3 = r1 + r2 (temporary inside loop)
	//   3: r1 = r3
	//   4: r2 = r2 - 1
	//   5: JumpGt.i64 2 r2 0
	//   6: ret r1
	// Here, r1 and r2 are live across the loop backward jump (inst 5 -> inst 2).
	// They MUST NOT share slots with each other or with r3!
	fn := &ir.Func{
		NumLocals: 1,
		Out: &ir.CompiledFunc{
			FrameSlots: 4,
		},
		Code: []ir.Inst{
			{Kind: ir.InstI64Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 1}, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 0}}},
			{Kind: ir.InstI64Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 10}}},
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 3}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 1}, {Kind: ir.ArgReg, Value: 2}}},
			{Kind: ir.InstI64Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 1}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 3}}},
			{Kind: ir.InstI64Sub, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 2}, {Kind: ir.ArgIntConst, Value: 1}}},
			ir.NewCondJump(ir.InstJumpGt, ir.Arg{Kind: ir.ArgBranch, Value: 2}, ir.Arg{Kind: ir.ArgReg, Value: 2}, ir.Arg{Kind: ir.ArgIntConst, Value: 0}, true),
			{Kind: ir.InstI64Ret, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 1}}},
		},
	}

	compressFuncSlots(fn)

	// r1 and r2 are concurrently live throughout the loop, so they require distinct slots.
	r1Slot := fn.Code[0].Dst.Value
	r2Slot := fn.Code[1].Dst.Value
	if r1Slot == r2Slot {
		t.Fatalf("r1 and r2 must have distinct slots, both got %d", r1Slot)
	}

	// Total slots must accommodate slot 0 (param), r1, r2, and r3
	if fn.Out.FrameSlots < 3 {
		t.Errorf("expected FrameSlots >= 3, got %d", fn.Out.FrameSlots)
	}
}
