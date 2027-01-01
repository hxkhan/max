package arm64

import (
	"encoding/binary"
	"testing"

	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/compiler/regalloc"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/wasm"
)

func TestFusable(t *testing.T) {
	r := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgReg, Value: v} }
	c := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: v} }
	op := func(k ir.InstKind, dst int64, a, b ir.Arg) ir.Inst {
		return ir.Inst{Kind: k, Dst: r(dst), Args: []ir.Arg{a, b}}
	}
	for _, tc := range []struct {
		name          string
		first, second ir.Inst
		want          bool
	}{
		{"add shifted", op(ir.InstI32Shl, 2, r(0), c(12)), op(ir.InstI32Add, 3, r(1), r(2)), true},
		{"add of a shifted first operand", op(ir.InstI64ShrU, 2, r(0), c(40)), op(ir.InstI64Add, 3, r(2), r(1)), true},
		{"shift by a register", op(ir.InstI32Shl, 2, r(0), r(1)), op(ir.InstI32Add, 3, r(1), r(2)), false},
		{"add with a constant", op(ir.InstI32Shl, 2, r(0), c(3)), op(ir.InstI32Add, 3, r(2), c(8)), false},
		{"sub of a shifted operand", op(ir.InstI32Shl, 2, r(0), c(3)), op(ir.InstI32Sub, 3, r(1), r(2)), true},
		{"sub from a shifted operand", op(ir.InstI32Shl, 2, r(0), c(3)), op(ir.InstI32Sub, 3, r(2), r(1)), false},
		{"add rotated", op(ir.InstI32Rotl, 2, r(0), c(3)), op(ir.InstI32Add, 3, r(1), r(2)), false},
		{"xor rotated", op(ir.InstI32Rotl, 2, r(0), c(3)), op(ir.InstI32Xor, 3, r(1), r(2)), true},
		{"other width", op(ir.InstI32Shl, 2, r(0), c(3)), op(ir.InstI64Add, 3, r(1), r(2)), false},
		{"field", op(ir.InstI32ShrU, 2, r(0), c(3)), op(ir.InstI32And, 3, r(2), c(0xFF)), true},
		{"field with holes", op(ir.InstI32ShrU, 2, r(0), c(3)), op(ir.InstI32And, 3, r(2), c(0xFD)), false},
		{"field of sign bits", op(ir.InstI32ShrS, 2, r(0), c(28)), op(ir.InstI32And, 3, r(2), c(0xFF)), false},
		{"multiply and add", op(ir.InstI64Mul, 2, r(0), r(1)), op(ir.InstI64Add, 3, r(2), r(1)), true},
		{"multiply and subtract", op(ir.InstI32Mul, 2, r(0), c(10)), op(ir.InstI32Sub, 3, r(1), r(2)), true},
		{"subtract from a product", op(ir.InstI32Mul, 2, r(0), c(10)), op(ir.InstI32Sub, 3, r(2), r(1)), false},
		{"multiply and or", op(ir.InstI32Mul, 2, r(0), r(1)), op(ir.InstI32Or, 3, r(2), r(1)), false},
		{"test", op(ir.InstI32And, 2, r(0), c(6)), ir.NewSet(ir.InstSetEq, r(3), r(2), c(0), false), true},
		{"compare", op(ir.InstI32And, 2, r(0), c(6)), ir.NewSet(ir.InstSetEq, r(3), r(2), c(2), false), false},
	} {
		ret := ir.InstI64Ret
		code := []ir.Inst{tc.first, tc.second, {Kind: ret, Args: []ir.Arg{r(3)}}}
		if got := regalloc.FindPairs(code, nil, nil, fusable)[0]; got != tc.want {
			t.Errorf("%s: fused = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// A branch on one bit is a test-bit branch, unless the function turns out to be too
// large for its reach.
func TestBitTestReach(t *testing.T) {
	r := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgReg, Value: v} }
	c := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: v} }
	// A jump over a br_table with targets entries, which take four bytes each.
	compile := func(targets int) (testBranches int) {
		table := ir.Inst{Kind: ir.InstJumpTable, Args: []ir.Arg{r(0), c(3)}}
		for range targets {
			table.Args = append(table.Args, c(3))
		}
		code := []ir.Inst{
			{Kind: ir.InstI32And, Dst: r(1), Args: []ir.Arg{r(0), c(8)}},
			ir.NewCondJump(ir.InstJumpEqual, ir.Arg{Kind: ir.ArgBranch, Value: 3}, r(1), c(0), false),
			table,
			{Kind: ir.InstI32Ret, Args: []ir.Arg{r(0)}},
		}
		code[3].Flags.SetJumpTarget(true)
		fn := &ir.Func{Code: code, Out: &ir.CompiledFunc{Name: "f", FrameSlots: 2, Params: []wasm.ValType{wasm.ValTypeI32}}}
		out, err := NewBackend().CompileFunc(fn, compiler.CompileContext{Options: compiler.Options{GuardPages: true}})
		if err != nil {
			t.Fatal(err)
		}
		for i := 0; i < 64; i += 4 {
			if binary.LittleEndian.Uint32(out.Code[i:])&0x7E000000 == 0x36000000 {
				testBranches++
			}
		}
		return testBranches
	}
	if farBranchesFromEnv {
		t.Skip("every branch is compiled as one that does not reach")
	}
	if n := compile(10); n != 1 {
		t.Errorf("a near target: %d test-bit branches, want 1", n)
	}
	if n := compile(10000); n != 0 {
		t.Errorf("a target out of reach: %d test-bit branches, want 0", n)
	}
}
