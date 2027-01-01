package amd64

import (
	"encoding/hex"
	"testing"
)

func TestSSEEncoding(t *testing.T) {
	tests := []struct {
		name     string
		emit     func(asm *Assembler)
		expected string
	}{
		{
			name:     "movss reg mem",
			emit:     func(a *Assembler) { a.MovssRegMem(XMM1, RSI, 8) },
			expected: "f30f114e08",
		},
		{
			name:     "movss mem reg",
			emit:     func(a *Assembler) { a.MovssMemReg(RSI, XMM1, 8) },
			expected: "f30f104e08",
		},
		{
			name:     "movss reg reg",
			emit:     func(a *Assembler) { a.MovssRegReg(XMM2, XMM1) },
			expected: "f30f10ca",
		},
		{
			name:     "movsd reg mem",
			emit:     func(a *Assembler) { a.MovsdRegMem(XMM1, RSI, 8) },
			expected: "f20f114e08",
		},
		{
			name:     "movsd mem reg",
			emit:     func(a *Assembler) { a.MovsdMemReg(RSI, XMM1, 8) },
			expected: "f20f104e08",
		},
		{
			name:     "movsd reg reg",
			emit:     func(a *Assembler) { a.MovsdRegReg(XMM2, XMM1) },
			expected: "f20f10ca",
		},
		{
			name:     "addss",
			emit:     func(a *Assembler) { a.AddssRegReg(XMM2, XMM1) },
			expected: "f30f58ca",
		},
		{
			name:     "addsd",
			emit:     func(a *Assembler) { a.AddsdRegReg(XMM2, XMM1) },
			expected: "f20f58ca",
		},
		{
			name:     "subss",
			emit:     func(a *Assembler) { a.SubssRegReg(XMM2, XMM1) },
			expected: "f30f5cca",
		},
		{
			name:     "subsd",
			emit:     func(a *Assembler) { a.SubsdRegReg(XMM2, XMM1) },
			expected: "f20f5cca",
		},
		{
			name:     "mulss",
			emit:     func(a *Assembler) { a.MulssRegReg(XMM2, XMM1) },
			expected: "f30f59ca",
		},
		{
			name:     "mulsd",
			emit:     func(a *Assembler) { a.MulsdRegReg(XMM2, XMM1) },
			expected: "f20f59ca",
		},
		{
			name:     "divss",
			emit:     func(a *Assembler) { a.DivssRegReg(XMM2, XMM1) },
			expected: "f30f5eca",
		},
		{
			name:     "divsd",
			emit:     func(a *Assembler) { a.DivsdRegReg(XMM2, XMM1) },
			expected: "f20f5eca",
		},
		{
			name:     "sqrtss",
			emit:     func(a *Assembler) { a.SqrtssRegReg(XMM2, XMM1) },
			expected: "f30f51ca",
		},
		{
			name:     "sqrtsd",
			emit:     func(a *Assembler) { a.SqrtsdRegReg(XMM2, XMM1) },
			expected: "f20f51ca",
		},
		{
			name:     "ucomiss",
			emit:     func(a *Assembler) { a.UcomissRegReg(XMM2, XMM1) },
			expected: "0f2eca",
		},
		{
			name:     "ucomisd",
			emit:     func(a *Assembler) { a.UcomisdRegReg(XMM2, XMM1) },
			expected: "660f2eca",
		},
		{
			name:     "cvtsi2ss (i32)",
			emit:     func(a *Assembler) { a.Cvtsi2ssRegReg(RAX, XMM1) },
			expected: "f30f2ac8",
		},
		{
			name:     "cvtsi2sdq (i64)",
			emit:     func(a *Assembler) { a.Cvtsi2sdqRegReg(RAX, XMM1) },
			expected: "f2480f2ac8",
		},
		{
			name:     "cvttss2si (f32 -> i32)",
			emit:     func(a *Assembler) { a.Cvttss2siRegReg(XMM2, RAX) },
			expected: "f30f2cc2",
		},
		{
			name:     "cvttsd2siq (f64 -> i64)",
			emit:     func(a *Assembler) { a.Cvttsd2siqRegReg(XMM2, RAX) },
			expected: "f2480f2cc2",
		},
		{
			name:     "roundss floor",
			emit:     func(a *Assembler) { a.RoundssRegReg(XMM2, XMM1, 0x01) },
			expected: "660f3a0aca01",
		},
		{
			name:     "roundsd ceil",
			emit:     func(a *Assembler) { a.RoundsdRegReg(XMM2, XMM1, 0x02) },
			expected: "660f3a0bca02",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			asm := NewAssembler()
			tt.emit(asm)
			codeLen := asm.Link()
			buf := make([]byte, codeLen)
			asm.Put(buf)
			got := hex.EncodeToString(buf)
			if got != tt.expected {
				t.Fatalf("got %s, want %s", got, tt.expected)
			}
		})
	}
}
