package amd64

// AluOp is an operation of the x86 ALU group. ADD, OR, AND, SUB, XOR and CMP share one
// encoding scheme and differ only in a 3-bit operation number, which is their AluOp:
//
//	op r/m, reg   opcode 8·op+1
//	op reg, r/m   opcode 8·op+3
//	op r/m, imm8  opcode 0x83, /op (sign-extended)
//	op r/m, imm32 opcode 0x81, /op (sign-extended)
//
// A REX.W prefix makes the operation 64-bit. ADC (2) and SBB (3) are left out, as the
// compiler never uses them.
type AluOp uint8

const (
	AluAdd AluOp = 0
	AluOr  AluOp = 1
	AluAnd AluOp = 4
	AluSub AluOp = 5
	AluXor AluOp = 6
	AluCmp AluOp = 7
)

// alu emits "op r/m, reg" (toReg false) or "op reg, r/m" (toReg true), where r/m is the
// register rm, or [rm+disp] when mem.
func (a *Assembler) alu(op AluOp, w64, toReg bool, reg, rm uint8, mem bool, disp int32) {
	inst := instruction{opcode: uint8(op)<<3 | 1, reg1: reg, reg2: rm, flags: flagModRM}
	if toReg {
		inst.opcode |= 2
	}
	if mem {
		inst.flags |= flagMemory
		inst.disp = disp
	}
	if w64 {
		inst.flags |= flagRexW
	}
	a.push(inst)
}

// aluImm emits "op r/m, v" with the shortest immediate. A 32-bit operation uses only the
// low 32 bits of v; a 64-bit one needs v to fit in 32 bits, sign-extended.
func (a *Assembler) aluImm(op AluOp, w64 bool, v int64, rm uint8, mem bool, disp int32) {
	if !w64 {
		v = int64(int32(v))
	}
	inst := instruction{opcode: 0x81, reg1: uint8(op), reg2: rm, flags: flagModRM | flagImm32, imm: v}
	if fitsInt8(v) {
		inst.opcode, inst.flags = 0x83, flagModRM|flagImm8
	}
	if mem {
		inst.flags |= flagMemory
		inst.disp = disp
	}
	if w64 {
		inst.flags |= flagRexW
	}
	a.push(inst)
}

// AluRegReg emits "op dst, src".
func (a *Assembler) AluRegReg(op AluOp, w64 bool, src, dst uint8) {
	a.alu(op, w64, false, src, dst, false, 0)
}

// AluMemReg emits "op dst, [base+disp]".
func (a *Assembler) AluMemReg(op AluOp, w64 bool, base, dst uint8, disp int32) {
	a.alu(op, w64, true, dst, base, true, disp)
}

// AluConstReg emits "op dst, v" (see aluImm for the range of v).
func (a *Assembler) AluConstReg(op AluOp, w64 bool, v int64, dst uint8) {
	a.aluImm(op, w64, v, dst, false, 0)
}

// AluConst32Mem emits "op [base+disp], v" with a 32-bit immediate even where a shorter
// one would do, so that the immediate can be patched in place.
func (a *Assembler) AluConst32Mem(op AluOp, w64 bool, v int32, base uint8, disp int32) {
	inst := instruction{opcode: 0x81, reg1: uint8(op), reg2: base, flags: flagModRM | flagMemory | flagImm32, imm: int64(v), disp: disp}
	if w64 {
		inst.flags |= flagRexW
	}
	a.push(inst)
}

// AluConstMem emits "op [base+disp], v" (see aluImm for the range of v).
func (a *Assembler) AluConstMem(op AluOp, w64 bool, v int64, base uint8, disp int32) {
	a.aluImm(op, w64, v, base, true, disp)
}

// Named forms. In the MemReg forms srcreg is the memory base.

func (a *Assembler) AddlRegReg(srcreg, dstreg uint8) { a.AluRegReg(AluAdd, false, srcreg, dstreg) }
func (a *Assembler) AddqRegReg(srcreg, dstreg uint8) { a.AluRegReg(AluAdd, true, srcreg, dstreg) }
func (a *Assembler) SublRegReg(srcreg, dstreg uint8) { a.AluRegReg(AluSub, false, srcreg, dstreg) }
func (a *Assembler) SubqRegReg(srcreg, dstreg uint8) { a.AluRegReg(AluSub, true, srcreg, dstreg) }
func (a *Assembler) AndlRegReg(srcreg, dstreg uint8) { a.AluRegReg(AluAnd, false, srcreg, dstreg) }
func (a *Assembler) AndqRegReg(srcreg, dstreg uint8) { a.AluRegReg(AluAnd, true, srcreg, dstreg) }
func (a *Assembler) OrlRegReg(srcreg, dstreg uint8)  { a.AluRegReg(AluOr, false, srcreg, dstreg) }
func (a *Assembler) OrqRegReg(srcreg, dstreg uint8)  { a.AluRegReg(AluOr, true, srcreg, dstreg) }
func (a *Assembler) XorlRegReg(srcreg, dstreg uint8) { a.AluRegReg(AluXor, false, srcreg, dstreg) }
func (a *Assembler) XorqRegReg(srcreg, dstreg uint8) { a.AluRegReg(AluXor, true, srcreg, dstreg) }

func (a *Assembler) AddlMemReg(srcreg, dstreg uint8, disp int32) {
	a.AluMemReg(AluAdd, false, srcreg, dstreg, disp)
}
func (a *Assembler) AddqMemReg(srcreg, dstreg uint8, disp int32) {
	a.AluMemReg(AluAdd, true, srcreg, dstreg, disp)
}
func (a *Assembler) SublMemReg(srcreg, dstreg uint8, disp int32) {
	a.AluMemReg(AluSub, false, srcreg, dstreg, disp)
}
func (a *Assembler) SubqMemReg(srcreg, dstreg uint8, disp int32) {
	a.AluMemReg(AluSub, true, srcreg, dstreg, disp)
}
func (a *Assembler) AndlMemReg(srcreg, dstreg uint8, disp int32) {
	a.AluMemReg(AluAnd, false, srcreg, dstreg, disp)
}
func (a *Assembler) AndqMemReg(srcreg, dstreg uint8, disp int32) {
	a.AluMemReg(AluAnd, true, srcreg, dstreg, disp)
}
func (a *Assembler) OrlMemReg(srcreg, dstreg uint8, disp int32) {
	a.AluMemReg(AluOr, false, srcreg, dstreg, disp)
}
func (a *Assembler) OrqMemReg(srcreg, dstreg uint8, disp int32) {
	a.AluMemReg(AluOr, true, srcreg, dstreg, disp)
}
func (a *Assembler) XorlMemReg(srcreg, dstreg uint8, disp int32) {
	a.AluMemReg(AluXor, false, srcreg, dstreg, disp)
}
func (a *Assembler) XorqMemReg(srcreg, dstreg uint8, disp int32) {
	a.AluMemReg(AluXor, true, srcreg, dstreg, disp)
}

func (a *Assembler) AddlConstReg(v int64, reg uint8) { a.AluConstReg(AluAdd, false, v, reg) }
func (a *Assembler) AddqConstReg(v int64, reg uint8) { a.AluConstReg(AluAdd, true, v, reg) }
func (a *Assembler) SubqConstReg(v int64, reg uint8) { a.AddqConstReg(-v, reg) }
func (a *Assembler) AndlConstReg(v int64, reg uint8) { a.AluConstReg(AluAnd, false, v, reg) }
func (a *Assembler) AndqConstReg(v int64, reg uint8) { a.AluConstReg(AluAnd, true, v, reg) }
func (a *Assembler) OrlConstReg(v int64, reg uint8)  { a.AluConstReg(AluOr, false, v, reg) }
func (a *Assembler) OrqConstReg(v int64, reg uint8)  { a.AluConstReg(AluOr, true, v, reg) }
func (a *Assembler) XorlConstReg(v int64, reg uint8) { a.AluConstReg(AluXor, false, v, reg) }
func (a *Assembler) XorqConstReg(v int64, reg uint8) { a.AluConstReg(AluXor, true, v, reg) }

func (a *Assembler) AddlConstMem(v int64, reg uint8, disp int32) {
	a.AluConstMem(AluAdd, false, v, reg, disp)
}
func (a *Assembler) AddqConstMem(v int64, reg uint8, disp int32) {
	a.AluConstMem(AluAdd, true, v, reg, disp)
}

// The CMP forms take their operands in comparison order: CmpqRegReg(x, y) emits
// "cmp x, y", which sets the flags from x-y.

func (a *Assembler) CmplRegReg(xreg, yreg uint8) { a.alu(AluCmp, false, true, xreg, yreg, false, 0) }
func (a *Assembler) CmpqRegReg(xreg, yreg uint8) { a.alu(AluCmp, true, true, xreg, yreg, false, 0) }

// CmplRegMem emits "cmp xreg, [yreg+disp]".
func (a *Assembler) CmplRegMem(xreg, yreg uint8, disp int32) {
	a.alu(AluCmp, false, true, xreg, yreg, true, disp)
}
func (a *Assembler) CmpqRegMem(xreg, yreg uint8, disp int32) {
	a.alu(AluCmp, true, true, xreg, yreg, true, disp)
}

func (a *Assembler) CmplConstReg(v int64, reg uint8) { a.AluConstReg(AluCmp, false, v, reg) }
func (a *Assembler) CmpqConstReg(v int64, reg uint8) { a.AluConstReg(AluCmp, true, v, reg) }

func (a *Assembler) CmplConstMem(v int64, reg uint8, disp int32) {
	a.AluConstMem(AluCmp, false, v, reg, disp)
}
func (a *Assembler) CmpqConstMem(v int64, reg uint8, disp int32) {
	a.AluConstMem(AluCmp, true, v, reg, disp)
}
