package amd64

import (
	"bytes"
	"testing"

	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/wasm"
)

// A bounds check is skipped when the same address register was already checked in the
// extended basic block with an end at least as large, and redone after the register is
// written or at a jump target.
func TestBoundsCheckReuse(t *testing.T) {
	r := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgReg, Value: v} }
	c := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: v} }
	code := []ir.Inst{
		{Kind: ir.InstI32Load, Dst: r(1), Args: []ir.Arg{r(0), c(4)}},       // check: end 8
		{Kind: ir.InstI32Load, Dst: r(2), Args: []ir.Arg{r(0), c(0)}},       // covered: end 4
		{Kind: ir.InstI32Store, Args: []ir.Arg{r(0), c(4), r(2)}},           // covered: end 8
		{Kind: ir.InstI32Load, Dst: r(3), Args: []ir.Arg{r(0), c(8)}},       // check: end 12
		{Kind: ir.InstI32Add, Dst: r(0), Args: []ir.Arg{r(0), c(1)}},        // r0 redefined
		{Kind: ir.InstI32Load, Dst: r(4), Args: []ir.Arg{r(0), c(0)}},       // check
		{Kind: ir.InstJump, Args: []ir.Arg{{Kind: ir.ArgBranch, Value: 7}}}, //
		{Kind: ir.InstI32Load, Dst: r(5), Args: []ir.Arg{r(0), c(0)}},       // check: jump target
		{Kind: ir.InstI32Ret, Args: []ir.Arg{r(5)}},
	}
	code[7].Flags.SetJumpTarget(true)
	fn := &ir.Func{Code: code, Out: &ir.CompiledFunc{Name: "f", FrameSlots: 6, Params: []wasm.ValType{wasm.ValTypeI32}}}

	for _, regalloc := range []bool{true, false} {
		out, err := NewBackend().CompileFunc(fn, compiler.CompileContext{Options: compiler.Options{DisableRegAlloc: !regalloc}})
		if err != nil {
			t.Fatal(err)
		}
		// cmp rcx, qword ptr [rdi+0x10] (env.memLen)
		if n := bytes.Count(out.Code, []byte{0x48, 0x3b, 0x4f, 0x10}); n != 4 {
			t.Errorf("regalloc=%v: %d bounds checks, want 4", regalloc, n)
		}
	}
}
