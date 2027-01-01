package amd64

// SseOp is a scalar SSE operation on XMM registers. The single- and double-precision
// forms share one encoding, F3 (single) or F2 (double), 0F, then the SseOp, and differ
// only in that prefix.
type SseOp uint8

const (
	SseMov  SseOp = 0x10
	SseSqrt SseOp = 0x51
	SseAdd  SseOp = 0x58
	SseMul  SseOp = 0x59
	SseSub  SseOp = 0x5C
	SseDiv  SseOp = 0x5E
)

// SseRegReg emits "op dst, src" in single (f32) or double precision.
func (a *Assembler) SseRegReg(op SseOp, double bool, src, dst uint8) {
	prefix := flagF3
	if double {
		prefix = flagF2
	}
	a.push(instruction{opcode: uint8(op), reg1: dst, reg2: src, flags: prefix | flag0F | flagModRM})
}

// Ucomis emits ucomiss or ucomisd, comparing dst with src.
func (a *Assembler) Ucomis(double bool, src, dst uint8) {
	inst := instruction{opcode: 0x2E, reg1: dst, reg2: src, flags: flag0F | flagModRM}
	if double {
		inst.flags |= flag66
	}
	a.push(inst)
}

// Round emits roundss or roundsd with the rounding mode (0 nearest, 1 floor, 2 ceil,
// 3 trunc).
func (a *Assembler) Round(double bool, src, dst uint8, mode byte) {
	inst := instruction{opcode: 0x0A, reg1: dst, reg2: src, flags: flag66 | flag0F | flag3A | flagModRM | flagImm8, imm: int64(mode)}
	if double {
		inst.opcode = 0x0B
	}
	a.push(inst)
}

// MovapsRegReg copies a whole XMM register. It is the way to move a float between
// registers: movss and movsd merge into the destination, and so wait for its old value.
func (a *Assembler) MovapsRegReg(src, dst uint8) {
	a.push(instruction{opcode: 0x28, reg1: dst, reg2: src, flags: flag0F | flagModRM})
}

func (a *Assembler) MovssRegReg(srcreg, dstreg uint8)  { a.SseRegReg(SseMov, false, srcreg, dstreg) }
func (a *Assembler) MovsdRegReg(srcreg, dstreg uint8)  { a.SseRegReg(SseMov, true, srcreg, dstreg) }
func (a *Assembler) AddssRegReg(srcreg, dstreg uint8)  { a.SseRegReg(SseAdd, false, srcreg, dstreg) }
func (a *Assembler) AddsdRegReg(srcreg, dstreg uint8)  { a.SseRegReg(SseAdd, true, srcreg, dstreg) }
func (a *Assembler) SubssRegReg(srcreg, dstreg uint8)  { a.SseRegReg(SseSub, false, srcreg, dstreg) }
func (a *Assembler) SubsdRegReg(srcreg, dstreg uint8)  { a.SseRegReg(SseSub, true, srcreg, dstreg) }
func (a *Assembler) MulssRegReg(srcreg, dstreg uint8)  { a.SseRegReg(SseMul, false, srcreg, dstreg) }
func (a *Assembler) MulsdRegReg(srcreg, dstreg uint8)  { a.SseRegReg(SseMul, true, srcreg, dstreg) }
func (a *Assembler) DivssRegReg(srcreg, dstreg uint8)  { a.SseRegReg(SseDiv, false, srcreg, dstreg) }
func (a *Assembler) DivsdRegReg(srcreg, dstreg uint8)  { a.SseRegReg(SseDiv, true, srcreg, dstreg) }
func (a *Assembler) SqrtssRegReg(srcreg, dstreg uint8) { a.SseRegReg(SseSqrt, false, srcreg, dstreg) }
func (a *Assembler) SqrtsdRegReg(srcreg, dstreg uint8) { a.SseRegReg(SseSqrt, true, srcreg, dstreg) }

func (a *Assembler) UcomissRegReg(srcreg, dstreg uint8) { a.Ucomis(false, srcreg, dstreg) }
func (a *Assembler) UcomisdRegReg(srcreg, dstreg uint8) { a.Ucomis(true, srcreg, dstreg) }

func (a *Assembler) RoundssRegReg(srcreg, dstreg uint8, mode byte) {
	a.Round(false, srcreg, dstreg, mode)
}
func (a *Assembler) RoundsdRegReg(srcreg, dstreg uint8, mode byte) {
	a.Round(true, srcreg, dstreg, mode)
}
