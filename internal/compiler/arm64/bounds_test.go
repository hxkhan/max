package arm64

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/ir"
	"github.com/hxkhan/max/internal/wasm"
)

// Without guard pages, a bounds check is skipped when the same address register was
// already checked in the extended basic block with an end at least as large, and redone
// after the register is written or at a jump target.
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
		// cmp x17, x0 (the access's end against env.memLen)
		if n := bytes.Count(out.Code, []byte{0x3f, 0x02, 0x00, 0xeb}); n != 4 {
			t.Errorf("regalloc=%v: %d bounds checks, want 4", regalloc, n)
		}
	}
}

// With guard pages, the memory's base plus an address is computed once into X15 and
// used by the accesses that follow at the same address register, until the register is
// written or a jump target.
func TestAddressBaseReuse(t *testing.T) {
	r := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgReg, Value: v} }
	c := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: v} }
	code := []ir.Inst{
		{Kind: ir.InstI32Load, Dst: r(1), Args: []ir.Arg{r(0), c(4)}},       // add
		{Kind: ir.InstI32Load, Dst: r(2), Args: []ir.Arg{r(0), c(8)}},       // reused
		{Kind: ir.InstI32Store, Args: []ir.Arg{r(0), c(4), r(2)}},           // reused
		{Kind: ir.InstI32Add, Dst: r(0), Args: []ir.Arg{r(0), c(1)}},        // r0 redefined
		{Kind: ir.InstI32Load, Dst: r(4), Args: []ir.Arg{r(0), c(4)}},       // add
		{Kind: ir.InstJump, Args: []ir.Arg{{Kind: ir.ArgBranch, Value: 6}}}, //
		{Kind: ir.InstI32Load, Dst: r(5), Args: []ir.Arg{r(0), c(4)}},       // add: jump target
		{Kind: ir.InstI32Ret, Args: []ir.Arg{r(5)}},
	}
	code[6].Flags.SetJumpTarget(true)
	fn := &ir.Func{Code: code, Out: &ir.CompiledFunc{Name: "f", FrameSlots: 6, Params: []wasm.ValType{wasm.ValTypeI32}}}

	for _, regalloc := range []bool{true, false} {
		out, err := NewBackend().CompileFunc(fn, compiler.CompileContext{Options: compiler.Options{GuardPages: true, DisableRegAlloc: !regalloc}})
		if err != nil {
			t.Fatal(err)
		}
		// add x15, x21, xN, for any N
		n := 0
		for i := 0; i+4 <= len(out.Code); i += 4 {
			if binary.LittleEndian.Uint32(out.Code[i:])&0xFFE0FFFF == 0x8B0002AF {
				n++
			}
		}
		if n != 3 {
			t.Errorf("regalloc=%v: %d address sums, want 3", regalloc, n)
		}
	}
}

// With guard pages, a store wider than a byte loads its last byte first, unless an
// access earlier in the block, a load or a store, reached as far from the same address.
func TestStoreProbeReuse(t *testing.T) {
	r := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgReg, Value: v} }
	c := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: v} }
	code := []ir.Inst{
		{Kind: ir.InstI32Store, Args: []ir.Arg{r(0), c(4), r(1)}},            // probe
		{Kind: ir.InstI32Store, Args: []ir.Arg{r(0), c(0), r(1)}},            // covered
		{Kind: ir.InstI32Load, Dst: r(2), Args: []ir.Arg{r(0), c(16)}},       // a load: no probe
		{Kind: ir.InstI32Store, Args: []ir.Arg{r(0), c(16), r(1)}},           // covered by it
		{Kind: ir.InstI64Store, Args: []ir.Arg{r(0), c(16), r(3)}},           // probe: further
		{Kind: ir.InstI32Store8, Args: []ir.Arg{r(0), c(100), r(1)}},         // a byte: no probe
		{Kind: ir.InstI32Store, Args: []ir.Arg{c(64), c(0), r(1)}},           // probe: a constant
		{Kind: ir.InstI32Store, Args: []ir.Arg{c(32), c(4), r(1)}},           // covered
		{Kind: ir.InstI32Add, Dst: r(0), Args: []ir.Arg{r(0), c(1)}},         // r0 redefined
		{Kind: ir.InstI32Store, Args: []ir.Arg{r(0), c(0), r(1)}},            // probe
		{Kind: ir.InstJump, Args: []ir.Arg{{Kind: ir.ArgBranch, Value: 11}}}, //
		{Kind: ir.InstI32Store, Args: []ir.Arg{r(0), c(0), r(1)}},            // probe: jump target
		{Kind: ir.InstI32Ret, Args: []ir.Arg{r(2)}},
	}
	code[11].Flags.SetJumpTarget(true)
	fn := &ir.Func{Code: code, Out: &ir.CompiledFunc{Name: "f", FrameSlots: 6, Params: []wasm.ValType{wasm.ValTypeI32, wasm.ValTypeI32}}}
	for _, regalloc := range []bool{true, false} {
		out, err := NewBackend().CompileFunc(fn, compiler.CompileContext{Options: compiler.Options{GuardPages: true, DisableRegAlloc: !regalloc}})
		if err != nil {
			t.Fatal(err)
		}
		// ldrb w17, [xN, #disp], for any N and disp
		n := 0
		for i := 0; i+4 <= len(out.Code); i += 4 {
			if binary.LittleEndian.Uint32(out.Code[i:])&0xFFC0001F == 0x39400011 {
				n++
			}
		}
		if n != 5 {
			t.Errorf("regalloc=%v: %d probes, want 5", regalloc, n)
		}
	}
}
