package amd64

// 128-bit SIMD instruction encoders (SSE, SSE2, SSSE3, SSE4.1, SSE4.2).

// --- Memory Moves (Loads & Stores) ---

func (a *Assembler) MovdquMemReg(basereg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x6F,
		reg1:   dstreg,
		reg2:   basereg,
		flags:  flagF3 | flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovdquRegMem(srcreg, basereg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x7F,
		reg1:   srcreg,
		reg2:   basereg,
		flags:  flagF3 | flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) MovdquRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x6F,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF3 | flag0F | flagModRM,
	})
}

func (a *Assembler) MovdqaRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x6F,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

// --- Bitwise Operations ---

func (a *Assembler) PandRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xDB,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PandMemReg(basereg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xDB,
		reg1:   dstreg,
		reg2:   basereg,
		flags:  flag66 | flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) PandnRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xDF,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PandnMemReg(basereg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xDF,
		reg1:   dstreg,
		reg2:   basereg,
		flags:  flag66 | flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) PorRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xEB,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PorMemReg(basereg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xEB,
		reg1:   dstreg,
		reg2:   basereg,
		flags:  flag66 | flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) PxorRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xEF,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PxorMemReg(basereg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0xEF,
		reg1:   dstreg,
		reg2:   basereg,
		flags:  flag66 | flag0F | flagModRM | flagMemory,
		disp:   disp,
	})
}

// --- Packed Integer Addition & Subtraction ---

func (a *Assembler) PaddbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xFC,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PaddwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xFD,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PadddRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xFE,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PaddqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xD4,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsubbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xF8,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsubwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xF9,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsubdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xFA,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsubqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xFB,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

// Saturating Add / Sub
func (a *Assembler) PaddsbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xEC,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PaddswRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xED,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PaddusbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xDC,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PadduswRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xDD,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsubsbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xE8,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsubswRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xE9,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsubusbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xD8,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsubuswRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xD9,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

// --- Packed Integer Multiplication ---

func (a *Assembler) PmullwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xD5,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PmulldRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x40,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmuludqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xF4,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PmulhwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xE5,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PmulhuwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xE4,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PmulhrswRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x0B,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmaddwdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xF5,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PmaddubswRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x04,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmuldqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x28,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

// --- Packed Integer Min / Max / Average / Abs ---

func (a *Assembler) PminubRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xDA,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PminsbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x38,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmaxubRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xDE,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PmaxsbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x3C,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PminswRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xEA,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PminuwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x3A,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmaxswRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xEE,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PmaxuwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x3E,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PminsdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x39,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PminudRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x3B,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmaxsdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x3D,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmaxudRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x3F,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PavgbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xE0,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PavgwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xE3,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PabsbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x1C,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PabswRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x1D,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PabsdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x1E,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

// --- Packed Integer Shifts ---

func (a *Assembler) PsllwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xF1,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PslldRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xF2,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsllqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xF3,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsrawRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xE1,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsradRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xE2,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsrlwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xD1,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsrldRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xD2,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsrlqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xD3,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PsllwImm(dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0x71,
		reg1:   op6,
		reg2:   dstreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) PslldImm(dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0x72,
		reg1:   op6,
		reg2:   dstreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) PsllqImm(dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0x73,
		reg1:   op6,
		reg2:   dstreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) PsrawImm(dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0x71,
		reg1:   op4,
		reg2:   dstreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) PsradImm(dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0x72,
		reg1:   op4,
		reg2:   dstreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) PsrlwImm(dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0x71,
		reg1:   op2,
		reg2:   dstreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) PsrldImm(dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0x72,
		reg1:   op2,
		reg2:   dstreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) PsrlqImm(dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0x73,
		reg1:   op2,
		reg2:   dstreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) Psrldq(dstreg uint8, bytes byte) {
	a.push(instruction{
		opcode: 0x73,
		reg1:   op3,
		reg2:   dstreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(bytes),
	})
}

func (a *Assembler) Pslldq(dstreg uint8, bytes byte) {
	a.push(instruction{
		opcode: 0x73,
		reg1:   op7,
		reg2:   dstreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(bytes),
	})
}

// --- Packed Integer Comparisons ---

func (a *Assembler) PcmpeqbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x74,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PcmpeqwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x75,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PcmpeqdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x76,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PcmpeqqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x29,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PcmpgtbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x64,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PcmpgtwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x65,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PcmpgtdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x66,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PcmpgtqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x37,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

// --- Pack & Unpack ---

func (a *Assembler) PacksswbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x63,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PackssdwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x6B,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PackuswbRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x67,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PackusdwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x2B,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PunpcklbwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x60,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PunpckhbwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x68,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PunpcklwdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x61,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PunpckhwdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x69,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PunpckldqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x62,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PunpckhdqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x6A,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PunpcklqdqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x6C,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PunpckhqdqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x6D,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

// Sign and Zero Extensions (SSE4.1)
func (a *Assembler) PmovsxbwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x20,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmovzxbwRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x30,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmovsxwdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x23,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmovzxwdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x33,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmovsxdqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x25,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmovzxdqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x35,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

// --- Shuffles, Blends, Bitmask & Lane Access ---

func (a *Assembler) PshufbRegReg(maskreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x00,
		reg1:   dstreg,
		reg2:   maskreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PshufbMemReg(basereg, dstreg uint8, disp int32) {
	a.push(instruction{
		opcode: 0x00,
		reg1:   dstreg,
		reg2:   basereg,
		flags:  flag66 | flag0F | flag38 | flagModRM | flagMemory,
		disp:   disp,
	})
}

func (a *Assembler) PshufdRegReg(srcreg, dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0x70,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) PshuflwRegReg(srcreg, dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0x70,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF2 | flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) MovddupRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x12,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF2 | flag0F | flagModRM,
	})
}

func (a *Assembler) PblendvbRegReg(srcreg, dstreg uint8) {
	// Implicit condition mask is in XMM0
	a.push(instruction{
		opcode: 0x10,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PtestRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x17,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag38 | flagModRM,
	})
}

func (a *Assembler) PmovmskbRegReg(srcreg, gpreg uint8) {
	a.push(instruction{
		opcode: 0xD7,
		reg1:   gpreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) MovmskpsRegReg(srcreg, gpreg uint8) {
	a.push(instruction{
		opcode: 0x50,
		reg1:   gpreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) MovmskpdRegReg(srcreg, gpreg uint8) {
	a.push(instruction{
		opcode: 0x50,
		reg1:   gpreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) PalignrRegReg(srcreg, dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0x0F,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag3A | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

// Pinsr: Insert GP register into XMM lane
func (a *Assembler) PinsrbRegReg(gpreg, xmmreg uint8, lane byte) {
	a.push(instruction{
		opcode: 0x20,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flag66 | flag0F | flag3A | flagModRM | flagImm8,
		imm:    int64(lane),
	})
}

func (a *Assembler) PinsrwRegReg(gpreg, xmmreg uint8, lane byte) {
	a.push(instruction{
		opcode: 0xC4,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(lane),
	})
}

func (a *Assembler) PinsrdRegReg(gpreg, xmmreg uint8, lane byte) {
	a.push(instruction{
		opcode: 0x22,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flag66 | flag0F | flag3A | flagModRM | flagImm8,
		imm:    int64(lane),
	})
}

func (a *Assembler) PinsrqRegReg(gpreg, xmmreg uint8, lane byte) {
	a.push(instruction{
		opcode: 0x22,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flag66 | flagRexW | flag0F | flag3A | flagModRM | flagImm8,
		imm:    int64(lane),
	})
}

// Pextr: Extract XMM lane into GP register
func (a *Assembler) PextrbRegReg(xmmreg, gpreg uint8, lane byte) {
	a.push(instruction{
		opcode: 0x14,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flag66 | flag0F | flag3A | flagModRM | flagImm8,
		imm:    int64(lane),
	})
}

func (a *Assembler) PextrwRegReg(xmmreg, gpreg uint8, lane byte) {
	// SSE2 PEXTRW has reg=dstreg(GP), rm=srcreg(XMM)
	a.push(instruction{
		opcode: 0xC5,
		reg1:   gpreg,
		reg2:   xmmreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(lane),
	})
}

func (a *Assembler) PextrdRegReg(xmmreg, gpreg uint8, lane byte) {
	a.push(instruction{
		opcode: 0x16,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flag66 | flag0F | flag3A | flagModRM | flagImm8,
		imm:    int64(lane),
	})
}

func (a *Assembler) PextrqRegReg(xmmreg, gpreg uint8, lane byte) {
	a.push(instruction{
		opcode: 0x16,
		reg1:   xmmreg,
		reg2:   gpreg,
		flags:  flag66 | flagRexW | flag0F | flag3A | flagModRM | flagImm8,
		imm:    int64(lane),
	})
}

// --- Packed Float Arithmetic (f32x4) ---

func (a *Assembler) AddpsRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x58,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) SubpsRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5C,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) MulpsRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x59,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) DivpsRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5E,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) SqrtpsRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x51,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) MaxpsRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5F,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) MinpsRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5D,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) AndnpsRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x55,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) CmppsRegReg(srcreg, dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0xC2,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) RoundpsRegReg(srcreg, dstreg uint8, mode byte) {
	a.push(instruction{
		opcode: 0x08,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag3A | flagModRM | flagImm8,
		imm:    int64(mode),
	})
}

// --- Packed Float Arithmetic (f64x2) ---

func (a *Assembler) AddpdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x58,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) SubpdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5C,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) MulpdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x59,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) DivpdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5E,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) SqrtpdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x51,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) MaxpdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5F,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) MinpdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5D,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) AndnpdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x55,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) CmppdRegReg(srcreg, dstreg uint8, imm byte) {
	a.push(instruction{
		opcode: 0xC2,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM | flagImm8,
		imm:    int64(imm),
	})
}

func (a *Assembler) RoundpdRegReg(srcreg, dstreg uint8, mode byte) {
	a.push(instruction{
		opcode: 0x09,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flag3A | flagModRM | flagImm8,
		imm:    int64(mode),
	})
}

// --- Conversions ---

func (a *Assembler) Cvtdq2psRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5B,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) Cvttps2dqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5B,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF3 | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvtdq2pdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xE6,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flagF3 | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvttpd2dqRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0xE6,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}

func (a *Assembler) Cvtps2pdRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5A,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag0F | flagModRM,
	})
}

func (a *Assembler) Cvtpd2psRegReg(srcreg, dstreg uint8) {
	a.push(instruction{
		opcode: 0x5A,
		reg1:   dstreg,
		reg2:   srcreg,
		flags:  flag66 | flag0F | flagModRM,
	})
}
