package amd64

import (
	"bytes"
	"testing"

	"github.com/hxkhan/max/internal/compiler"
	"github.com/hxkhan/max/internal/ir"
)

// Compiling the same IR function twice must produce the same code and frame size, and
// leave the IR's frame size alone: the backend reports its callee-saved save area in the
// result.
func TestCompileFuncIdempotent(t *testing.T) {
	r := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgReg, Value: v} }
	c := func(v int64) ir.Arg { return ir.Arg{Kind: ir.ArgIntConst, Value: v} }

	// Eight hot loop variables exhaust the six caller-saved leaf registers, so the
	// allocator must also use callee-saved ones.
	var code []ir.Inst
	for v := int64(0); v < 8; v++ {
		code = append(code, ir.Inst{Kind: ir.InstI64Mov, Dst: r(v), Args: []ir.Arg{c(v + 1)}})
	}
	loop := int64(len(code))
	for rep := 0; rep < 3; rep++ {
		for v := int64(0); v < 8; v++ {
			code = append(code, ir.Inst{Kind: ir.InstI64Add, Dst: r(v), Args: []ir.Arg{r(v), r((v + 1) % 8)}})
		}
	}
	code = append(code,
		ir.NewCondJump(ir.InstJumpLt, ir.Arg{Kind: ir.ArgBranch, Value: loop}, r(0), c(1000), true),
		ir.Inst{Kind: ir.InstI64Ret, Args: []ir.Arg{r(7)}},
	)
	fn := &ir.Func{Code: code, Out: &ir.CompiledFunc{Name: "hot", FrameSlots: 8}}

	b := NewBackend()
	first, err := b.CompileFunc(fn, compiler.CompileContext{})
	if err != nil {
		t.Fatalf("first compile: %v", err)
	}
	if first.BackendSlots == 0 {
		t.Fatalf("test needs callee-saved registers; got no backend slots")
	}
	firstCode := append([]byte(nil), first.Code...)

	second, err := b.CompileFunc(fn, compiler.CompileContext{})
	if err != nil {
		t.Fatalf("second compile: %v", err)
	}
	if fn.Out.FrameSlots != 8 || second.BackendSlots != first.BackendSlots {
		t.Errorf("frame changed across compiles: FrameSlots %d (want 8), backend slots %d -> %d",
			fn.Out.FrameSlots, first.BackendSlots, second.BackendSlots)
	}
	if !bytes.Equal(firstCode, second.Code) {
		t.Errorf("recompiled code differs (%d vs %d bytes)", len(firstCode), len(second.Code))
	}
}
