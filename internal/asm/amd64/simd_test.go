package amd64

import (
	"encoding/hex"
	"testing"
)

func TestSIMDEncoding(t *testing.T) {
	tests := []struct {
		name     string
		emit     func(a *Assembler)
		expected string
	}{
		// Memory moves
		{
			name:     "movdqu mem reg",
			emit:     func(a *Assembler) { a.MovdquMemReg(RSI, XMM1, 16) },
			expected: "f30f6f4e10",
		},
		{
			name:     "movdqu reg mem",
			emit:     func(a *Assembler) { a.MovdquRegMem(XMM1, RSI, 16) },
			expected: "f30f7f4e10",
		},
		{
			name:     "movdqu reg reg",
			emit:     func(a *Assembler) { a.MovdquRegReg(XMM2, XMM1) },
			expected: "f30f6fca",
		},
		{
			name:     "movdqa reg reg",
			emit:     func(a *Assembler) { a.MovdqaRegReg(XMM2, XMM1) },
			expected: "660f6fca",
		},

		// Bitwise
		{
			name:     "pand reg reg",
			emit:     func(a *Assembler) { a.PandRegReg(XMM2, XMM1) },
			expected: "660fdbca",
		},
		{
			name:     "pandn reg reg",
			emit:     func(a *Assembler) { a.PandnRegReg(XMM2, XMM1) },
			expected: "660fdfca",
		},
		{
			name:     "por reg reg",
			emit:     func(a *Assembler) { a.PorRegReg(XMM2, XMM1) },
			expected: "660febca",
		},
		{
			name:     "pxor reg reg",
			emit:     func(a *Assembler) { a.PxorRegReg(XMM2, XMM1) },
			expected: "660fefca",
		},

		// Packed integer arithmetic
		{
			name:     "paddb",
			emit:     func(a *Assembler) { a.PaddbRegReg(XMM2, XMM1) },
			expected: "660ffcca",
		},
		{
			name:     "paddw",
			emit:     func(a *Assembler) { a.PaddwRegReg(XMM2, XMM1) },
			expected: "660ffdca",
		},
		{
			name:     "paddd",
			emit:     func(a *Assembler) { a.PadddRegReg(XMM2, XMM1) },
			expected: "660ffeca",
		},
		{
			name:     "paddq",
			emit:     func(a *Assembler) { a.PaddqRegReg(XMM2, XMM1) },
			expected: "660fd4ca",
		},
		{
			name:     "psubb",
			emit:     func(a *Assembler) { a.PsubbRegReg(XMM2, XMM1) },
			expected: "660ff8ca",
		},
		{
			name:     "psubd",
			emit:     func(a *Assembler) { a.PsubdRegReg(XMM2, XMM1) },
			expected: "660ffaca",
		},
		{
			name:     "pmullw",
			emit:     func(a *Assembler) { a.PmullwRegReg(XMM2, XMM1) },
			expected: "660fd5ca",
		},
		{
			name:     "pmulld",
			emit:     func(a *Assembler) { a.PmulldRegReg(XMM2, XMM1) },
			expected: "660f3840ca",
		},
		{
			name:     "pabsb",
			emit:     func(a *Assembler) { a.PabsbRegReg(XMM2, XMM1) },
			expected: "660f381cca",
		},
		{
			name:     "pabsd",
			emit:     func(a *Assembler) { a.PabsdRegReg(XMM2, XMM1) },
			expected: "660f381eca",
		},

		// Min / Max
		{
			name:     "pmaxub",
			emit:     func(a *Assembler) { a.PmaxubRegReg(XMM2, XMM1) },
			expected: "660fdeca",
		},
		{
			name:     "pminsb",
			emit:     func(a *Assembler) { a.PminsbRegReg(XMM2, XMM1) },
			expected: "660f3838ca",
		},

		// Shifts
		{
			name:     "pslld imm",
			emit:     func(a *Assembler) { a.PslldImm(XMM1, 4) },
			expected: "660f72f104",
		},
		{
			name:     "psrad imm",
			emit:     func(a *Assembler) { a.PsradImm(XMM1, 4) },
			expected: "660f72e104",
		},
		{
			name:     "psrldq",
			emit:     func(a *Assembler) { a.Psrldq(XMM1, 8) },
			expected: "660f73d908",
		},

		// Comparisons
		{
			name:     "pcmpeqd",
			emit:     func(a *Assembler) { a.PcmpeqdRegReg(XMM2, XMM1) },
			expected: "660f76ca",
		},
		{
			name:     "pcmpgtd",
			emit:     func(a *Assembler) { a.PcmpgtdRegReg(XMM2, XMM1) },
			expected: "660f66ca",
		},

		// Shuffles & Mask
		{
			name:     "pshufb",
			emit:     func(a *Assembler) { a.PshufbRegReg(XMM2, XMM1) },
			expected: "660f3800ca",
		},
		{
			name:     "pshufd",
			emit:     func(a *Assembler) { a.PshufdRegReg(XMM2, XMM1, 0x4E) },
			expected: "660f70ca4e",
		},
		{
			name:     "pmovmskb",
			emit:     func(a *Assembler) { a.PmovmskbRegReg(XMM1, RAX) },
			expected: "660fd7c1",
		},
		{
			name:     "pblendvb",
			emit:     func(a *Assembler) { a.PblendvbRegReg(XMM2, XMM1) },
			expected: "660f3810ca",
		},

		// Insert & Extract
		{
			name:     "pinsrb",
			emit:     func(a *Assembler) { a.PinsrbRegReg(RAX, XMM1, 0) },
			expected: "660f3a20c800",
		},
		{
			name:     "pextrb",
			emit:     func(a *Assembler) { a.PextrbRegReg(XMM1, RAX, 0) },
			expected: "660f3a14c800",
		},
		{
			name:     "pextrw",
			emit:     func(a *Assembler) { a.PextrwRegReg(XMM1, RAX, 0) },
			expected: "660fc5c100",
		},

		// Float Vector (f32x4 / f64x2)
		{
			name:     "addps",
			emit:     func(a *Assembler) { a.AddpsRegReg(XMM2, XMM1) },
			expected: "0f58ca",
		},
		{
			name:     "addpd",
			emit:     func(a *Assembler) { a.AddpdRegReg(XMM2, XMM1) },
			expected: "660f58ca",
		},
		{
			name:     "mulps",
			emit:     func(a *Assembler) { a.MulpsRegReg(XMM2, XMM1) },
			expected: "0f59ca",
		},
		{
			name:     "mulpd",
			emit:     func(a *Assembler) { a.MulpdRegReg(XMM2, XMM1) },
			expected: "660f59ca",
		},
		{
			name:     "roundps",
			emit:     func(a *Assembler) { a.RoundpsRegReg(XMM2, XMM1, 1) },
			expected: "660f3a08ca01",
		},
		{
			name:     "palignr",
			emit:     func(a *Assembler) { a.PalignrRegReg(XMM2, XMM1, 4) },
			expected: "660f3a0fca04",
		},
		{
			name:     "pmuldq",
			emit:     func(a *Assembler) { a.PmuldqRegReg(XMM2, XMM1) },
			expected: "660f3828ca",
		},
		{
			name:     "pmaddubsw",
			emit:     func(a *Assembler) { a.PmaddubswRegReg(XMM2, XMM1) },
			expected: "660f3804ca",
		},
		{
			name:     "pshufb mem",
			emit:     func(a *Assembler) { a.PshufbMemReg(RSI, XMM1, 16) },
			expected: "660f38004e10",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			asm := NewAssembler()
			tc.emit(asm)
			size := asm.Link()
			buf := make([]byte, size)
			asm.Put(buf)
			got := hex.EncodeToString(buf)
			if got != tc.expected {
				t.Errorf("encoding %s: got %s, want %s", tc.name, got, tc.expected)
			}
		})
	}
}
