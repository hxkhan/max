package amd64

import (
	"github.com/hxkhan/max/internal/asm/amd64"
	"github.com/hxkhan/max/internal/compiler/regalloc"
	"github.com/hxkhan/max/internal/ir"
	"testing"
)

func TestAnalyzeLoopRegisters(t *testing.T) {
	// sum:
	//   0: r1 = I64Mov 1
	//   1: r2 = I64Mov 0
	//   2: JumpGt.i64 6 r1 r0
	//   3: r2 = I64Add r2 r1
	//   4: r1 = I64Add r1 1
	//   5: Jump 2
	//   6: I64Ret r2
	sumFn := &ir.Func{
		Code: []ir.Inst{
			{Kind: ir.InstI64Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 1}, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 1}}},
			{Kind: ir.InstI64Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 0}}},
			ir.NewCondJump(ir.InstJumpGt, ir.Arg{Kind: ir.ArgBranch, Value: 6}, ir.Arg{Kind: ir.ArgReg, Value: 1}, ir.Arg{Kind: ir.ArgReg, Value: 0}, true),
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 2}, {Kind: ir.ArgReg, Value: 1}}},
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 1}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 1}, {Kind: ir.ArgIntConst, Value: 1}}},
			{Kind: ir.InstJump, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 2}}},
			{Kind: ir.InstI64Ret, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 2}}},
		},
	}

	ra := analyzeRegisters(sumFn, nil, nil)
	if len(ra.Class[regalloc.IntClass].Promoted) != 3 {
		t.Fatalf("expected 3 promoted registers for sum, got %d", len(ra.Class[regalloc.IntClass].Promoted))
	}

	// In leaf functions without calls, caller-saved registers are preferred:
	// r1 should be R8 (most used: 4 times)
	// r2 should be R9 (second: 2 times)
	// r0 should be R10 (third: 1 time)
	p1, ok1 := webPhys(&ra, ir.Arg{Kind: ir.ArgReg, Value: 1})
	p2, ok2 := webPhys(&ra, ir.Arg{Kind: ir.ArgReg, Value: 2})
	p0, ok0 := webPhys(&ra, ir.Arg{Kind: ir.ArgReg, Value: 0})

	if !ok1 || p1 != amd64.R8 {
		t.Errorf("expected r1 -> R8, got %v, %v", p1, ok1)
	}
	if !ok2 || p2 != amd64.R9 {
		t.Errorf("expected r2 -> R9, got %v, %v", p2, ok2)
	}
	if !ok0 || p0 != amd64.R10 {
		t.Errorf("expected r0 -> R10, got %v, %v", p0, ok0)
	}
	if ra.NumCalleeSavedUsed > 0 {
		t.Errorf("expected leaf function to use 0 callee-saved registers, got %d", ra.NumCalleeSavedUsed)
	}

	// add (no loops, leaf function) -> promoted to caller-saved registers with zero callee-saved overhead
	addFn := &ir.Func{
		Code: []ir.Inst{
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 0}, {Kind: ir.ArgReg, Value: 1}}},
			{Kind: ir.InstI64Ret, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 2}}},
		},
	}
	raAdd := analyzeRegisters(addFn, nil, nil)
	if len(raAdd.Class[regalloc.IntClass].Promoted) != 3 {
		t.Fatalf("expected 3 promoted registers for add in leaf function, got %d", len(raAdd.Class[regalloc.IntClass].Promoted))
	}
	if raAdd.NumCalleeSavedUsed > 0 {
		t.Errorf("expected add to use 0 callee-saved registers, got %d", raAdd.NumCalleeSavedUsed)
	}
}

func TestAnalyzeLoopRegisters_MemoryLoop(t *testing.T) {
	// mem_sum loop with linear memory load should promote induction variables
	memSumFn := &ir.Func{
		Code: []ir.Inst{
			{Kind: ir.InstI32Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 0}}},
			{Kind: ir.InstI64Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 3}, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 0}}},
			// .L2:
			ir.NewCondJump(ir.InstJumpAboveEq, ir.Arg{Kind: ir.ArgBranch, Value: 10}, ir.Arg{Kind: ir.ArgReg, Value: 2}, ir.Arg{Kind: ir.ArgReg, Value: 1}, false),
			{Kind: ir.InstI32Shl, Dst: ir.Arg{Kind: ir.ArgReg, Value: 6}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 2}, {Kind: ir.ArgIntConst, Value: 2}}},
			{Kind: ir.InstI32Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 5}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 0}, {Kind: ir.ArgReg, Value: 6}}},
			{Kind: ir.InstI32Load, Dst: ir.Arg{Kind: ir.ArgReg, Value: 5}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 5}, {Kind: ir.ArgIntConst, Value: 0}}},
			{Kind: ir.InstI64ExtendI32U, Dst: ir.Arg{Kind: ir.ArgReg, Value: 5}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 5}}},
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 3}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 3}, {Kind: ir.ArgReg, Value: 5}}},
			{Kind: ir.InstI32Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 2}, {Kind: ir.ArgIntConst, Value: 1}}},
			{Kind: ir.InstJump, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 2}}},
			// .L10:
			{Kind: ir.InstI64Ret, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 3}}},
		},
	}
	ra := analyzeRegisters(memSumFn, nil, nil)
	if len(ra.Class[regalloc.IntClass].Promoted) < 3 {
		t.Fatalf("expected at least 3 promoted registers for memSum, got %d", len(ra.Class[regalloc.IntClass].Promoted))
	}

	// r5 should be promoted (used 6 times) -> R8
	// r2 should be promoted (used 4 times) -> R9
	p5, ok5 := webPhys(&ra, ir.Arg{Kind: ir.ArgReg, Value: 5})
	p2, ok2 := webPhys(&ra, ir.Arg{Kind: ir.ArgReg, Value: 2})
	if !ok5 || p5 != amd64.R8 {
		t.Errorf("expected r5 -> R8, got %v, %v", p5, ok5)
	}
	if !ok2 || p2 != amd64.R9 {
		t.Errorf("expected r2 -> R9, got %v, %v", p2, ok2)
	}
}

func TestAnalyzeLoopRegisters_FloatLoop(t *testing.T) {
	// Loop with float accumulator:
	//   r0: len (i32)
	//   r1: i (i32)
	//   r2: sum (f64)
	//   r3: step (f64)
	floatLoopFn := &ir.Func{
		Code: []ir.Inst{
			{Kind: ir.InstI32Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 1}, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 0}}},
			{Kind: ir.InstI64Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgDoubleConst, Value: 0}}},
			{Kind: ir.InstI64Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 3}, Args: []ir.Arg{{Kind: ir.ArgDoubleConst, Value: 1}}},
			// .L3:
			ir.NewCondJump(ir.InstJumpAboveEq, ir.Arg{Kind: ir.ArgBranch, Value: 7}, ir.Arg{Kind: ir.ArgReg, Value: 1}, ir.Arg{Kind: ir.ArgReg, Value: 0}, false),
			{Kind: ir.InstF64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 2}, {Kind: ir.ArgReg, Value: 3}}},
			{Kind: ir.InstI32Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 1}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 1}, {Kind: ir.ArgIntConst, Value: 1}}},
			{Kind: ir.InstJump, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 3}}},
			// .L7:
			{Kind: ir.InstF64Ret, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 2}}},
		},
	}
	ra := analyzeRegisters(floatLoopFn, nil, nil)
	// r1 (i32) should be promoted to integer R8 (first caller-saved in leaf pool)
	// r2 (f64) should be promoted to float XMM3 (first available pool register after scratch XMM0..XMM2)
	pInt, okInt := webPhys(&ra, ir.Arg{Kind: ir.ArgReg, Value: 1})
	pFloat, okFloat := webFloatPhys(&ra, ir.Arg{Kind: ir.ArgReg, Value: 2})
	if !okInt || pInt != amd64.R8 {
		t.Errorf("expected r1 -> R8, got %v, %v", pInt, okInt)
	}
	if !okFloat || pFloat != amd64.XMM3 {
		t.Errorf("expected r2 -> XMM3, got %v, %v", pFloat, okFloat)
	}
}

func TestAnalyzeRegisters_FunctionWithCalls(t *testing.T) {
	// Function with call:
	//   0: r1 = I64Mov 10
	//   1: r2 = CallStatic targetFunc(r1)
	//   2: r3 = I64Add r1 r2
	//   3: r4 = I64Mov 1
	//   4: r4 = I64Add r4 r4
	//   5: r4 = I64Add r4 r4
	//   6: r3 = I64Add r3 r4
	//   7: I64Ret r3
	fn := &ir.Func{
		Code: []ir.Inst{
			{Kind: ir.InstI64Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 1}, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 10}}},
			{Kind: ir.InstCallStatic, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 1}, {Kind: ir.ArgReg, Value: 1}}},
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 3}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 1}, {Kind: ir.ArgReg, Value: 2}}},
			{Kind: ir.InstI64Mov, Dst: ir.Arg{Kind: ir.ArgReg, Value: 4}, Args: []ir.Arg{{Kind: ir.ArgIntConst, Value: 1}}},
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 4}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 4}, {Kind: ir.ArgReg, Value: 4}}},
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 4}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 4}, {Kind: ir.ArgReg, Value: 4}}},
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 3}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 3}, {Kind: ir.ArgReg, Value: 4}}},
			{Kind: ir.InstI64Ret, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 3}}},
		},
	}
	ra := analyzeRegisters(fn, nil, nil)
	if !ra.HasCalls {
		t.Fatalf("expected hasCalls=true")
	}
	// Under Split-Pool Allocation, r1 crosses the call at index 1 (def at 0, used at 2)
	// and has count 3 >= minThreshold, so it is promoted to callee-saved R12.
	p1, ok1 := webPhys(&ra, ir.Arg{Kind: ir.ArgReg, Value: 1})
	if !ok1 {
		t.Fatalf("expected r1 to be promoted to callee-saved register across call")
	}
	if p1 != amd64.R12 {
		t.Errorf("expected r1 -> R12 (callee-saved), got %v", p1)
	}
	if ra.NumCalleeSavedUsed == 0 || ra.NumCalleeSavedUsed != 1 || ra.CalleeSavedUsed[0] != amd64.R12 {
		t.Errorf("expected ra.CalleeSavedUsed to record R12, got %+v", ra.CalleeSavedUsed)
	}

	// r4 is used 5 times after the call (def at 3, last use at 6), never crossing the call at index 1.
	// It should receive caller-saved R8.
	p4, ok4 := webPhys(&ra, ir.Arg{Kind: ir.ArgReg, Value: 4})
	if !ok4 {
		t.Fatalf("expected r4 to be promoted")
	}
	if p4 != amd64.R8 {
		t.Errorf("expected r4 -> R8, got %v", p4)
	}
}

func TestAnalyzeRegisters_StraightLinePromotion(t *testing.T) {
	// Straight-line function with repeated register usage:
	// r0 is used 4 times without any loops.
	fn := &ir.Func{
		Code: []ir.Inst{
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 1}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 0}, {Kind: ir.ArgIntConst, Value: 1}}},
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 2}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 0}, {Kind: ir.ArgIntConst, Value: 2}}},
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 3}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 0}, {Kind: ir.ArgIntConst, Value: 3}}},
			{Kind: ir.InstI64Add, Dst: ir.Arg{Kind: ir.ArgReg, Value: 4}, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 0}, {Kind: ir.ArgIntConst, Value: 4}}},
			{Kind: ir.InstI64Ret, Args: []ir.Arg{{Kind: ir.ArgReg, Value: 4}}},
		},
	}
	ra := analyzeRegisters(fn, nil, nil)
	p0, ok0 := webPhys(&ra, ir.Arg{Kind: ir.ArgReg, Value: 0})
	if !ok0 {
		t.Fatalf("expected r0 to be promoted in straight-line function")
	}
	if p0 != amd64.R8 {
		t.Errorf("expected r0 -> R8, got %v", p0)
	}
}

// webPhys and webFloatPhys return the register of arg's first promoted web, whatever the
// position: these hand-built functions give each register a single web.
func webPhys(ra *regalloc.Allocation, arg ir.Arg) (uint8, bool) {
	return firstWebPhys(ra.Class[regalloc.IntClass].Promoted, arg)
}

func webFloatPhys(ra *regalloc.Allocation, arg ir.Arg) (uint8, bool) {
	return firstWebPhys(ra.Class[regalloc.FloatClass].Promoted, arg)
}

func firstWebPhys(promoted []regalloc.Promoted, arg ir.Arg) (uint8, bool) {
	for _, p := range promoted {
		if arg.Kind == ir.ArgReg && p.Vreg == arg.Value {
			return p.Phys, true
		}
	}
	return 0, false
}
