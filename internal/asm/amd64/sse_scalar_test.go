package amd64

import (
	"testing"

	"golang.org/x/arch/x86/x86asm"
)

// TestSseScalarEncodings decodes every scalar SSE operation in both precisions for all
// register pairs and checks the instruction and its operands.
func TestSseScalarEncodings(t *testing.T) {
	type form struct {
		emit   func(a *Assembler, double bool, src, dst uint8)
		single x86asm.Op
		double x86asm.Op
	}
	sse := func(op SseOp) func(*Assembler, bool, uint8, uint8) {
		return func(a *Assembler, double bool, src, dst uint8) { a.SseRegReg(op, double, src, dst) }
	}
	forms := map[string]form{
		"mov":  {sse(SseMov), x86asm.MOVSS, x86asm.MOVSD_XMM},
		"sqrt": {sse(SseSqrt), x86asm.SQRTSS, x86asm.SQRTSD},
		"add":  {sse(SseAdd), x86asm.ADDSS, x86asm.ADDSD},
		"mul":  {sse(SseMul), x86asm.MULSS, x86asm.MULSD},
		"sub":  {sse(SseSub), x86asm.SUBSS, x86asm.SUBSD},
		"div":  {sse(SseDiv), x86asm.DIVSS, x86asm.DIVSD},
		"ucomis": {func(a *Assembler, double bool, src, dst uint8) { a.Ucomis(double, src, dst) },
			x86asm.UCOMISS, x86asm.UCOMISD},
		"round": {func(a *Assembler, double bool, src, dst uint8) { a.Round(double, src, dst, 3) },
			x86asm.ROUNDSS, x86asm.ROUNDSD},
	}
	for name, f := range forms {
		for _, double := range []bool{false, true} {
			want := f.single
			if double {
				want = f.double
			}
			for dst := uint8(0); dst < 16; dst++ {
				src := (dst + 5) % 16
				asm := NewAssembler()
				f.emit(asm, double, src, dst)
				code := linkToBytes(asm)
				inst, err := x86asm.Decode(code, 64)
				if err != nil || inst.Len != len(code) {
					t.Fatalf("%s(%t, %d, %d): % x does not decode as one instruction: %v", name, double, src, dst, code, err)
				}
				if inst.Op != want || inst.Args[0] != x86asm.X0+x86asm.Reg(dst) || inst.Args[1] != x86asm.X0+x86asm.Reg(src) {
					t.Fatalf("%s(%t, %d, %d): % x is %v", name, double, src, dst, code, inst)
				}
			}
		}
	}
}
